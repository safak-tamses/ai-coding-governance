package aigwpluginruntime

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	aigwvalidation "github.com/ai-coding-governance/aigw/crates/aigw-validation"
)

func writePlugin(t *testing.T, dir string, pub ed25519.PublicKey, priv ed25519.PrivateKey) string {
	t.Helper()
	entry := filepath.Join(dir, "plugin.sh")
	script := "#!/bin/sh\ncat >/dev/null\n" +
		`printf '%s' '{"passed":false,"findings":[{"rule_id":"ext","severity":"HIGH","message":"from plugin"}]}'` + "\n"
	if err := os.WriteFile(entry, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	sig, err := SignArtifact(entry, priv)
	if err != nil {
		t.Fatal(err)
	}
	m := Manifest{ID: "ext.demo", Version: "0.1.0", Type: "ext", Entrypoint: "plugin.sh", Signature: sig, TimeoutSeconds: 5}
	mb, _ := json.Marshal(m)
	mp := filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(mp, mb, 0o644); err != nil {
		t.Fatal(err)
	}
	return mp
}

func TestSignedPluginRuns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh plugin not portable to windows")
	}
	dir := t.TempDir()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	mp := writePlugin(t, dir, pub, priv)

	host := NewHost(pub)
	rt := aigwvalidation.NewRuntime()
	if _, err := host.Register(rt, mp); err != nil {
		t.Fatalf("register failed: %v", err)
	}
	res, err := rt.Run(context.Background(), "ext", aigwvalidation.ValidationContext{Content: []byte("x")})
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	if res.Passed || len(res.Findings) != 1 || res.Findings[0].Message != "from plugin" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestTamperedPluginRejected(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip()
	}
	dir := t.TempDir()
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	mp := writePlugin(t, dir, pub, priv)
	// Tamper with the entrypoint after signing.
	if err := os.WriteFile(filepath.Join(dir, "plugin.sh"), []byte("#!/bin/sh\necho hacked\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	host := NewHost(pub)
	if _, err := host.Load(mp); err != ErrBadSignature {
		t.Fatalf("expected ErrBadSignature, got %v", err)
	}
}
