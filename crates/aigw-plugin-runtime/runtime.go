package aigwpluginruntime

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	aigwvalidation "github.com/ai-coding-governance/aigw/crates/aigw-validation"
)

// This package runs validator plugins in an isolated child process with a
// signed artifact, a hard timeout, a minimal environment and (by default) no
// network — the "equivalent isolated execution model" the master plan allows
// alongside WASM/WASI (§10.2). A plugin reads a ValidationContext as JSON on
// stdin and writes a ValidationResult as JSON on stdout.

var (
	ErrUnsigned       = errors.New("plugin artifact signature missing")
	ErrBadSignature   = errors.New("plugin artifact signature invalid")
	ErrPluginProtocol = errors.New("plugin returned invalid output")
	ErrPluginTimeout  = errors.New("plugin timed out")
)

// Manifest describes a signed plugin (master plan §10.2).
type Manifest struct {
	ID             string   `json:"id"`
	Version        string   `json:"version"`
	Type           string   `json:"type"`       // validator type key (e.g. "ast")
	Entrypoint     string   `json:"entrypoint"` // path to executable, relative to manifest dir
	Args           []string `json:"args,omitempty"`
	Signature      string   `json:"signature"` // base64 Ed25519 over the entrypoint bytes
	TimeoutSeconds int      `json:"timeout_seconds"`
	Network        bool     `json:"network"` // default false
	dir            string
}

// contentHashHex returns the sha256 of a file (for audit metadata).
func contentHashHex(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// SignArtifact signs a plugin entrypoint file and returns the base64 signature.
func SignArtifact(path string, priv ed25519.PrivateKey) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(ed25519.Sign(priv, data)), nil
}

// verify checks the entrypoint bytes against the manifest signature + pubkey.
func (m *Manifest) verify(pub ed25519.PublicKey) error {
	if m.Signature == "" {
		return ErrUnsigned
	}
	sig, err := base64.StdEncoding.DecodeString(m.Signature)
	if err != nil {
		return ErrBadSignature
	}
	data, err := os.ReadFile(filepath.Join(m.dir, m.Entrypoint))
	if err != nil {
		return err
	}
	if !ed25519.Verify(pub, data, sig) {
		return ErrBadSignature
	}
	return nil
}

// Host runs signed plugins, trusting a single registry public key.
type Host struct {
	trust ed25519.PublicKey
}

// NewHost creates a plugin host that trusts artifacts signed by trust.
func NewHost(trust ed25519.PublicKey) *Host { return &Host{trust: trust} }

// Load reads and signature-verifies a plugin manifest file.
func (h *Host) Load(manifestPath string) (*Manifest, error) {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	m.dir = filepath.Dir(manifestPath)
	if err := m.verify(h.trust); err != nil {
		return nil, err
	}
	return &m, nil
}

// pluginValidator adapts a signed plugin to the Validator interface.
type pluginValidator struct {
	host *Host
	m    *Manifest
}

func (p *pluginValidator) ID() string      { return p.m.ID }
func (p *pluginValidator) Version() string { return p.m.Version }

func (p *pluginValidator) Validate(ctx context.Context, vc aigwvalidation.ValidationContext) (aigwvalidation.ValidationResult, error) {
	in, err := json.Marshal(vc)
	if err != nil {
		return aigwvalidation.ValidationResult{}, err
	}
	timeout := time.Duration(p.m.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	entry := filepath.Join(p.m.dir, p.m.Entrypoint)
	cmd := exec.CommandContext(cctx, entry, p.m.Args...)
	cmd.Dir = p.m.dir
	// Minimal environment; no network capability is granted here (the sandbox
	// layer enforces egress — this host just withholds inherited env/secrets).
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	cmd.Stdin = bytes.NewReader(in)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb

	if err := cmd.Run(); err != nil {
		if cctx.Err() == context.DeadlineExceeded {
			return aigwvalidation.ValidationResult{}, ErrPluginTimeout
		}
		return aigwvalidation.ValidationResult{}, fmt.Errorf("%w: %s", ErrPluginProtocol, errb.String())
	}
	var res aigwvalidation.ValidationResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		return aigwvalidation.ValidationResult{}, ErrPluginProtocol
	}
	return res, nil
}

// Register loads a plugin and registers it into a validation runtime under its
// declared type key.
func (h *Host) Register(rt *aigwvalidation.Runtime, manifestPath string) (*Manifest, error) {
	m, err := h.Load(manifestPath)
	if err != nil {
		return nil, err
	}
	rt.Register(m.Type, &pluginValidator{host: h, m: m})
	return m, nil
}
