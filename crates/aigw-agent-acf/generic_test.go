package aigwacf

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestMCPAdapterInstallVerifyUninstall(t *testing.T) {
	dir := t.TempDir()
	a := NewMCPAdapter(MCPAdapter{
		AdapterID:       "demo",
		ProjectDir:      dir,
		MCPConfigRel:    ".demo/mcp.json",
		MCPContainerKey: "mcpServers",
	})
	ctx := context.Background()

	rep, err := a.InstallGateway(ctx, GatewayConfig{WorkspaceRoot: dir})
	if err != nil || !rep.Changed {
		t.Fatalf("install failed: %+v %v", rep, err)
	}
	// Config file exists and is valid JSON with our server.
	if _, err := os.Stat(filepath.Join(dir, ".demo/mcp.json")); err != nil {
		t.Fatalf("config not written: %v", err)
	}
	vr, _ := a.VerifyEnforcement(ctx)
	if !vr.Verified {
		t.Fatalf("verify should pass after install: %+v", vr)
	}
	// Idempotent second install.
	if _, err := a.InstallGateway(ctx, GatewayConfig{WorkspaceRoot: dir}); err != nil {
		t.Fatalf("second install failed: %v", err)
	}
	ur, err := a.UninstallGateway(ctx)
	if err != nil || !ur.Restored {
		t.Fatalf("uninstall failed: %+v %v", ur, err)
	}
	if MCPServerRegistered(filepath.Join(dir, ".demo/mcp.json"), "mcpServers", "aigw") {
		t.Fatal("server should be gone after uninstall")
	}
}

func TestWrapperOnlyAdapter(t *testing.T) {
	a := NewMCPAdapter(MCPAdapter{AdapterID: "wrap", MCPConfigRel: ""})
	rep, err := a.InstallGateway(context.Background(), GatewayConfig{})
	if err != nil || rep.Changed {
		t.Fatalf("wrapper-only install should be no-op: %+v %v", rep, err)
	}
	vr, _ := a.VerifyEnforcement(context.Background())
	if !vr.Verified {
		t.Fatal("wrapper-only verify should pass")
	}
}
