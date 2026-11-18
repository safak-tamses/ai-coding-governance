package codex

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	aigwacf "github.com/ai-coding-governance/aigw/crates/aigw-agent-acf"
)

func TestCodexTOMLInstallVerifyUninstall(t *testing.T) {
	dir := t.TempDir()
	a := New()
	a.ProjectDir = dir
	ctx := context.Background()

	rep, err := a.InstallGateway(ctx, aigwacf.GatewayConfig{WorkspaceRoot: dir})
	if err != nil || !rep.Changed {
		t.Fatalf("install: %+v %v", rep, err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, ".codex", "config.toml"))
	if !strings.Contains(string(data), "[mcp_servers.aigw]") || !strings.Contains(string(data), "gateway-agent") {
		t.Fatalf("toml missing MCP block:\n%s", data)
	}
	// Idempotent.
	rep2, _ := a.InstallGateway(ctx, aigwacf.GatewayConfig{WorkspaceRoot: dir})
	if rep2.Changed {
		t.Fatal("second install should be idempotent")
	}
	vr, _ := a.VerifyEnforcement(ctx)
	if !vr.Verified {
		t.Fatal("verify should pass")
	}
	if _, err := a.UninstallGateway(ctx); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(filepath.Join(dir, ".codex", "config.toml"))
	if strings.Contains(string(data), "[mcp_servers.aigw]") {
		t.Fatalf("block should be removed:\n%s", data)
	}
}
