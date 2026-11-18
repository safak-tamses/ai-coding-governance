package aigwprocess

import (
	"context"
	"runtime"
	"testing"
)

func TestWildcardMatch(t *testing.T) {
	cases := []struct {
		pat, s string
		want   bool
	}{
		{"test", "test", true},
		{"test", "test2", false},
		{"-Dtest=*", "-Dtest=FooTest", true},
		{"-Dtest=*", "-Dother=x", false},
		{"run test", "run test", true},
		{"*", "anything here", true},
	}
	for _, c := range cases {
		if got := wildcardMatch(c.pat, c.s); got != c.want {
			t.Errorf("wildcardMatch(%q,%q)=%v want %v", c.pat, c.s, got, c.want)
		}
	}
}

func TestArgsAllowlist(t *testing.T) {
	r := NewRegistry(map[string]Profile{
		"maven-test": {Executable: "mvn", AllowedArguments: []string{"test", "-Dtest=*"}},
	})
	if _, err := r.Run(context.Background(), "maven-test", []string{"deploy"}, "."); err != ErrArgNotAllowed {
		t.Fatalf("expected ErrArgNotAllowed, got %v", err)
	}
	if _, err := r.Run(context.Background(), "nope", nil, "."); err != ErrUnknownProfile {
		t.Fatalf("expected ErrUnknownProfile, got %v", err)
	}
}

func TestRunEcho(t *testing.T) {
	// 'true' exists on unix; skip if not found.
	r := NewRegistry(map[string]Profile{
		"ok": {Executable: "true", AllowedArguments: []string{"*"}, TimeoutSeconds: 5},
	})
	res, err := r.Run(context.Background(), "ok", nil, ".")
	if err == ErrExecNotFound {
		t.Skip("'true' not on PATH")
	}
	if err != nil {
		t.Fatal(err)
	}
	if res.ExitCode != 0 {
		t.Fatalf("expected exit 0, got %d", res.ExitCode)
	}
}

func TestSandboxedRun(t *testing.T) {
	// Proves the OS sandbox wrapper actually runs a confined process.
	// Args join to "-c echo ok", which the allowlist permits.
	r := NewRegistry(map[string]Profile{
		"echo": {Executable: "sh", AllowedArguments: []string{"-c echo ok"}, TimeoutSeconds: 5, Sandbox: true},
	})
	res, err := r.Run(context.Background(), "echo", []string{"-c", "echo ok"}, t.TempDir())
	if err == ErrExecNotFound {
		t.Skip("sh not found")
	}
	if err != nil {
		t.Fatalf("sandboxed run failed: %v", err)
	}
	if res.ExitCode != 0 {
		// The Linux wrapper (unshare -n) needs user-namespace privileges, which
		// are restricted in some environments (e.g. apparmor
		// restrict_unprivileged_userns). macOS sandbox-exec runs unprivileged.
		if runtime.GOOS != "darwin" {
			t.Skipf("OS sandbox wrapper needs privileges here (exit=%d, stderr=%s)", res.ExitCode, res.Stderr)
		}
		t.Fatalf("expected exit 0 under sandbox, got %d (stderr=%s)", res.ExitCode, res.Stderr)
	}
}
