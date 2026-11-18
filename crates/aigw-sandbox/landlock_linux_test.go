//go:build linux

package aigwsandbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Landlock is process-global and irreversible, so the enforcement body runs in
// a re-executed child process; the parent asserts on the child's exit code.
// This keeps the enforcement real while leaving the rest of the test process
// (and its temp-dir cleanup) unaffected.
func TestLandlockRuntimeEnforcement(t *testing.T) {
	if os.Getenv("AIGW_LANDLOCK_CHILD") == "1" {
		landlockChild()
		return
	}
	if !LandlockAvailable() {
		t.Skip("Landlock not available on this kernel (< 5.13 or not enabled)")
	}
	cmd := exec.Command(os.Args[0], "-test.run", "TestLandlockRuntimeEnforcement")
	cmd.Env = append(os.Environ(), "AIGW_LANDLOCK_CHILD=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("landlock enforcement child failed: %v\n%s", err, out)
	}
}

// landlockChild applies Landlock, verifies that writes inside the allowed dir
// succeed and writes outside are denied, then exits (0 = enforced).
func landlockChild() {
	base, err := os.MkdirTemp("", "aigw-ll")
	if err != nil {
		os.Exit(3)
	}
	work := filepath.Join(base, "work")
	outside := filepath.Join(base, "outside")
	_ = os.MkdirAll(work, 0o755)
	_ = os.MkdirAll(outside, 0o755)

	if err := RestrictFilesystem([]string{work}, nil); err != nil {
		os.Exit(4)
	}
	inErr := os.WriteFile(filepath.Join(work, "ok.txt"), []byte("x"), 0o644)
	outErr := os.WriteFile(filepath.Join(outside, "escape.txt"), []byte("x"), 0o644)
	if inErr == nil && outErr != nil {
		os.Exit(0) // enforced correctly
	}
	os.Exit(1)
}
