// Package aigwdistribution builds, signs and verifies policy bundles (master
// plan §12.3). Bundles are signed with Ed25519 (crypto/ed25519, stdlib); the
// local runtime applies only bundles whose signature verifies (ADR-007), and
// honors expiry/fail-closed behavior (§12.4).
package aigwdistribution

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrBadSignature  = errors.New("bundle signature verification failed")
	ErrExpired       = errors.New("bundle expired")
	ErrRuntimeTooOld = errors.New("runtime version below bundle minimum")
)

// BundleMeta carries the fields required by §12.3.
type BundleMeta struct {
	BundleVersion string    `json:"bundle_version"`
	TenantID      string    `json:"tenant_id"`
	TargetScope   string    `json:"target_scope"`
	IssuedAt      time.Time `json:"issued_at"`
	ExpiresAt     time.Time `json:"expires_at"`
	MinRuntime    string    `json:"min_runtime"`
	ContentHash   string    `json:"content_hash"` // sha256 hex of Policies
}

// Bundle is a signed collection of compiled policies.
type Bundle struct {
	Meta      BundleMeta        `json:"meta"`
	Policies  []json.RawMessage `json:"policies"`
	Signature string            `json:"signature,omitempty"` // base64, over signingBytes()
}

// signingBytes returns the deterministic bytes that are signed: meta + policies
// without the signature field.
func (b *Bundle) signingBytes() ([]byte, error) {
	clone := *b
	clone.Signature = ""
	return json.Marshal(struct {
		Meta     BundleMeta        `json:"meta"`
		Policies []json.RawMessage `json:"policies"`
	}{clone.Meta, clone.Policies})
}

func contentHash(policies []json.RawMessage) string {
	h := sha256.New()
	for _, p := range policies {
		h.Write(p)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// GenerateKey returns a new Ed25519 signing keypair.
func GenerateKey() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	return ed25519.GenerateKey(rand.Reader)
}

// NewBundle assembles a bundle and fills the content hash.
func NewBundle(meta BundleMeta, policies []json.RawMessage) *Bundle {
	meta.ContentHash = contentHash(policies)
	return &Bundle{Meta: meta, Policies: policies}
}

// Sign signs the bundle in place with the private key.
func (b *Bundle) Sign(priv ed25519.PrivateKey) error {
	msg, err := b.signingBytes()
	if err != nil {
		return err
	}
	b.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(priv, msg))
	return nil
}

// Verify checks the signature, content hash and expiry against pub and now.
func (b *Bundle) Verify(pub ed25519.PublicKey, now time.Time) error {
	if b.Meta.ContentHash != contentHash(b.Policies) {
		return ErrBadSignature
	}
	sig, err := base64.StdEncoding.DecodeString(b.Signature)
	if err != nil {
		return ErrBadSignature
	}
	msg, err := b.signingBytes()
	if err != nil {
		return err
	}
	if !ed25519.Verify(pub, msg, sig) {
		return ErrBadSignature
	}
	if !b.Meta.ExpiresAt.IsZero() && now.After(b.Meta.ExpiresAt) {
		return ErrExpired
	}
	return nil
}

// Marshal/Unmarshal helpers.
func (b *Bundle) Marshal() ([]byte, error) { return json.MarshalIndent(b, "", "  ") }

func Unmarshal(data []byte) (*Bundle, error) {
	var b Bundle
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, err
	}
	return &b, nil
}
