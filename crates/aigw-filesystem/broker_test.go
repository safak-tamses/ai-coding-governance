package aigwfilesystem

import (
	"os"
	"path/filepath"
	"testing"
)

func newTestBroker(t *testing.T) (*Broker, string) {
	t.Helper()
	dir := t.TempDir()
	b, err := NewBroker(dir)
	if err != nil {
		t.Fatal(err)
	}
	return b, dir
}

func TestCreateReadAndHash(t *testing.T) {
	b, _ := newTestBroker(t)
	if err := b.CreateFile("src/A.java", []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := b.CreateFile("src/A.java", []byte("x")); err != ErrExists {
		t.Fatalf("expected ErrExists, got %v", err)
	}
	data, err := b.ReadFile("src/A.java")
	if err != nil || string(data) != "hello" {
		t.Fatalf("read failed: %q %v", data, err)
	}
	h, _ := b.Hash("src/A.java")
	if h == "" {
		t.Fatal("empty hash")
	}
}

func TestApplyPatchOptimisticConcurrency(t *testing.T) {
	b, _ := newTestBroker(t)
	_ = b.CreateFile("f.txt", []byte("v1"))
	h, _ := b.Hash("f.txt")
	if err := b.ApplyPatch("f.txt", []byte("v2"), "deadbeef"); err != ErrHashMismatch {
		t.Fatalf("expected hash mismatch, got %v", err)
	}
	if err := b.ApplyPatch("f.txt", []byte("v2"), h); err != nil {
		t.Fatalf("apply with correct hash failed: %v", err)
	}
	data, _ := b.ReadFile("f.txt")
	if string(data) != "v2" {
		t.Fatalf("expected v2, got %q", data)
	}
}

func TestTraversalRejected(t *testing.T) {
	b, _ := newTestBroker(t)
	for _, p := range []string{"../escape.txt", "a/../../escape.txt", "/etc/passwd"} {
		if _, err := b.ReadFile(p); err != ErrOutsideWorkspace && !os.IsNotExist(err) {
			// For "/etc/passwd" absolute -> ErrOutsideWorkspace expected.
			if err != ErrOutsideWorkspace {
				t.Fatalf("path %q not rejected (err=%v)", p, err)
			}
		}
		if err := b.CreateFile(p, []byte("x")); err != ErrOutsideWorkspace {
			t.Fatalf("write to %q not rejected: %v", p, err)
		}
	}
}

func TestSymlinkEscapeRejected(t *testing.T) {
	b, root := newTestBroker(t)
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	_ = os.WriteFile(secret, []byte("top secret"), 0o644)
	// Create a symlink inside the workspace pointing outside.
	link := filepath.Join(root, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	if _, err := b.ReadFile("link/secret.txt"); err != ErrOutsideWorkspace {
		t.Fatalf("symlink escape not blocked: %v", err)
	}
}
