package aigwpluginruntime

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"

	aigwvalidation "github.com/ai-coding-governance/aigw/crates/aigw-validation"
)

// WASM/WASI plugin host (master plan §10.2). Validators compiled to WASM run in
// the wazero sandbox — a true in-process isolated execution model with no
// ambient filesystem/network access unless explicitly granted. The .wasm
// artifact is Ed25519-signature-verified before instantiation (plugin signing).

// WASMManifest describes a signed WASM plugin.
type WASMManifest struct {
	ID             string `json:"id"`
	Version        string `json:"version"`
	Type           string `json:"type"`
	Wasm           string `json:"wasm"`      // path to .wasm, relative to manifest dir
	Signature      string `json:"signature"` // base64 Ed25519 over the .wasm bytes
	TimeoutSeconds int    `json:"timeout_seconds"`
	dir            string
}

// WASMHost runs signed WASM plugins, trusting a single registry public key.
type WASMHost struct {
	trust ed25519.PublicKey
}

// NewWASMHost creates a host trusting artifacts signed by trust.
func NewWASMHost(trust ed25519.PublicKey) *WASMHost { return &WASMHost{trust: trust} }

type wasmValidator struct {
	wasm    []byte
	id, ver string
	timeout time.Duration
}

func (v *wasmValidator) ID() string      { return v.id }
func (v *wasmValidator) Version() string { return v.ver }

func (v *wasmValidator) Validate(ctx context.Context, vc aigwvalidation.ValidationContext) (aigwvalidation.ValidationResult, error) {
	in, err := json.Marshal(vc)
	if err != nil {
		return aigwvalidation.ValidationResult{}, err
	}
	cctx, cancel := context.WithTimeout(ctx, v.timeout)
	defer cancel()

	rt := wazero.NewRuntime(cctx)
	defer rt.Close(cctx)
	wasi_snapshot_preview1.MustInstantiate(cctx, rt)

	var stdout bytes.Buffer
	cfg := wazero.NewModuleConfig().
		WithStdin(bytes.NewReader(in)).
		WithStdout(&stdout).
		WithArgs("plugin")

	_, err = rt.InstantiateWithConfig(cctx, v.wasm, cfg)
	if err != nil {
		var exit *sys.ExitError
		if errors.As(err, &exit) {
			if exit.ExitCode() != 0 {
				return aigwvalidation.ValidationResult{}, errors.New("wasm plugin exited non-zero")
			}
			// exit code 0 is a normal WASI return.
		} else {
			return aigwvalidation.ValidationResult{}, err
		}
	}
	var res aigwvalidation.ValidationResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		return aigwvalidation.ValidationResult{}, ErrPluginProtocol
	}
	return res, nil
}

// LoadWASM reads and signature-verifies a WASM plugin manifest, returning a
// Validator ready to register.
func (h *WASMHost) LoadWASM(manifestPath string) (aigwvalidation.Validator, *WASMManifest, error) {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, nil, err
	}
	var m WASMManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, nil, err
	}
	m.dir = filepath.Dir(manifestPath)
	wasmBytes, err := os.ReadFile(filepath.Join(m.dir, m.Wasm))
	if err != nil {
		return nil, nil, err
	}
	if m.Signature == "" {
		return nil, nil, ErrUnsigned
	}
	sig, err := base64.StdEncoding.DecodeString(m.Signature)
	if err != nil {
		return nil, nil, ErrBadSignature
	}
	if !ed25519.Verify(h.trust, wasmBytes, sig) {
		return nil, nil, ErrBadSignature
	}
	timeout := time.Duration(m.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &wasmValidator{wasm: wasmBytes, id: m.ID, ver: m.Version, timeout: timeout}, &m, nil
}

// RegisterWASM loads and registers a WASM plugin into a validation runtime.
func (h *WASMHost) RegisterWASM(rt *aigwvalidation.Runtime, manifestPath string) (*WASMManifest, error) {
	v, m, err := h.LoadWASM(manifestPath)
	if err != nil {
		return nil, err
	}
	rt.Register(m.Type, v)
	return m, nil
}
