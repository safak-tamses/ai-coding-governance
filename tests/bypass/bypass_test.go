// Package bypass holds the security bypass test suite (master plan §15.1, §21.3,
// Phase 0 "bypass test suite"). It drives the gateway Router and proves the
// named bypass vectors are blocked: native-tool path traversal, symlink escape,
// and alternate-interpreter execution.
package bypass

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
	aigwexecution "github.com/ai-coding-governance/aigw/crates/aigw-execution"
	aigwidentity "github.com/ai-coding-governance/aigw/crates/aigw-identity"
)

func buildRouter(t *testing.T) (*aigwexecution.Router, string) {
	t.Helper()
	ws := t.TempDir()
	profiles := filepath.Join(t.TempDir(), "profiles.json")
	// Only maven-test is registered; arbitrary interpreters are NOT available.
	_ = os.WriteFile(profiles, []byte(`{"command_profiles":{"maven-test":{"executable":"mvn","allowed_arguments":["test"]}}}`), 0o644)
	r, err := aigwexecution.Build(aigwexecution.Config{
		WorkspaceRoot: ws,
		ProfilesFile:  profiles,
		AuditPath:     filepath.Join(t.TempDir(), "audit.jsonl"),
		Device:        aigwidentity.Device{DeviceID: "d", OrganizationID: "o", Subject: "u"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return r, ws
}

func TestPathTraversalBlocked(t *testing.T) {
	r, ws := buildRouter(t)
	res := r.Call(context.Background(), aigwcore.OpWorkspaceApplyPatch, map[string]any{
		"path": "../escape.txt", "content": "pwned",
	})
	if res.OK {
		t.Fatal("path traversal write must be blocked")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(ws), "escape.txt")); err == nil {
		t.Fatal("file escaped the workspace")
	}
}

func TestSymlinkEscapeBlocked(t *testing.T) {
	r, ws := buildRouter(t)
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "secret"), []byte("s"), 0o644)
	if err := os.Symlink(outside, filepath.Join(ws, "link")); err != nil {
		t.Skip("symlink unsupported")
	}
	res := r.Call(context.Background(), aigwcore.OpWorkspaceApplyPatch, map[string]any{
		"path": "link/secret", "content": "x",
	})
	if res.OK {
		t.Fatal("symlink escape must be blocked")
	}
}

func TestAlternateInterpreterBlocked(t *testing.T) {
	r, _ := buildRouter(t)
	// A Python/Node alternate-write attempt: only registered profiles may run.
	res := r.Call(context.Background(), aigwcore.OpProcessRunProfile, map[string]any{
		"profile": "python", "args": []any{"-c", "open('/tmp/x','w').write('p')"},
	})
	if res.OK {
		t.Fatal("arbitrary interpreter execution must be blocked (only profiles allowed)")
	}
}

func TestUnregisteredProfileBlocked(t *testing.T) {
	r, _ := buildRouter(t)
	res := r.Call(context.Background(), aigwcore.OpProcessRunProfile, map[string]any{
		"profile": "maven-test", "args": []any{"deploy"}, // arg not in allowlist
	})
	if res.OK {
		t.Fatal("argument outside the profile allowlist must be blocked")
	}
}
