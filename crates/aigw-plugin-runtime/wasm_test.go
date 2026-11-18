package aigwpluginruntime

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	aigwvalidation "github.com/ai-coding-governance/aigw/crates/aigw-validation"
)

// Uses the committed testdata/plugin.wasm (built from testdata/wasmsrc with
// GOOS=wasip1 GOARCH=wasm). Proves a real signed WASM validator runs in wazero.
func TestWASMPluginRuns(t *testing.T) {
	wasmBytes, err := os.ReadFile("testdata/plugin.wasm")
	if err != nil {
		t.Skipf("plugin.wasm not built: %v", err)
	}
	dir := t.TempDir()
	wasmPath := filepath.Join(dir, "plugin.wasm")
	if err := os.WriteFile(wasmPath, wasmBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, wasmBytes))
	m := WASMManifest{ID: "wasm.demo", Version: "0.1.0", Type: "wasm", Wasm: "plugin.wasm", Signature: sig, TimeoutSeconds: 30}
	mb, _ := json.Marshal(m)
	mp := filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(mp, mb, 0o644); err != nil {
		t.Fatal(err)
	}

	host := NewWASMHost(pub)
	rt := aigwvalidation.NewRuntime()
	if _, err := host.RegisterWASM(rt, mp); err != nil {
		t.Fatalf("register wasm: %v", err)
	}

	// FORBIDDEN marker => plugin fails.
	bad, err := rt.Run(context.Background(), "wasm", aigwvalidation.ValidationContext{Content: []byte("line with FORBIDDEN token"), RuleID: "r"})
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	if bad.Passed || len(bad.Findings) == 0 {
		t.Fatalf("expected wasm plugin to fail on FORBIDDEN: %+v", bad)
	}

	// Clean content => passes.
	ok, err := rt.Run(context.Background(), "wasm", aigwvalidation.ValidationContext{Content: []byte("all clean here"), RuleID: "r"})
	if err != nil {
		t.Fatal(err)
	}
	if !ok.Passed {
		t.Fatalf("expected pass on clean content: %+v", ok)
	}
}

func TestWASMTamperRejected(t *testing.T) {
	wasmBytes, err := os.ReadFile("testdata/plugin.wasm")
	if err != nil {
		t.Skip("plugin.wasm not built")
	}
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "plugin.wasm"), wasmBytes, 0o644)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	// Sign DIFFERENT bytes => signature won't match the artifact.
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte("other")))
	m := WASMManifest{ID: "x", Version: "1", Type: "wasm", Wasm: "plugin.wasm", Signature: sig}
	mb, _ := json.Marshal(m)
	mp := filepath.Join(dir, "manifest.json")
	_ = os.WriteFile(mp, mb, 0o644)
	if _, _, err := NewWASMHost(pub).LoadWASM(mp); err != ErrBadSignature {
		t.Fatalf("expected ErrBadSignature, got %v", err)
	}
}
