// Package lifecycle verifies the daemon lifecycle (master plan §7, §22 "Daemon
// crash recovery", "Graceful shutdown"). It builds and runs the real
// gateway-agent binary, waits until it is serving on a Unix socket, then sends
// SIGTERM and asserts a clean (exit 0) shutdown with socket cleanup.
package lifecycle

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestGatewayLifecycleGracefulShutdown(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not on PATH")
	}
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "gateway-agent")
	build := exec.Command("go", "build", "-o", bin, "./apps/gateway-agent")
	build.Dir = "../.." // module root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}

	ws := t.TempDir()
	// Unix socket paths are limited (~104 chars on macOS), so keep it short.
	sock := filepath.Join("/tmp", fmt.Sprintf("aigw-lc-%d.sock", os.Getpid()))
	defer os.Remove(sock)
	cmd := exec.Command(bin, "serve", "--workspace", ws, "--socket", sock)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	// Wait for the daemon to be serving (socket exists).
	ready := false
	for i := 0; i < 150; i++ {
		if _, err := os.Stat(sock); err == nil {
			ready = true
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	if !ready {
		_ = cmd.Process.Kill()
		t.Fatalf("daemon never created its socket\nstderr:\n%s", errBuf.String())
	}

	// Graceful shutdown via SIGTERM.
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("expected clean exit, got %v", err)
		}
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("daemon did not shut down within 5s")
	}

	// ServeUnix cleans up its socket on exit.
	if _, err := os.Stat(sock); err == nil {
		t.Fatal("socket not cleaned up after shutdown")
	}
}
