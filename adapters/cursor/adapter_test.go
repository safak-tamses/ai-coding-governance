package cursor

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	aigwacf "github.com/ai-coding-governance/aigw/crates/aigw-agent-acf"
)

func TestCursorHooksAndMCP(t *testing.T) {
	dir := t.TempDir()
	a := New()
	a.ProjectDir = dir
	ctx := context.Background()

	if _, err := a.InstallGateway(ctx, aigwacf.GatewayConfig{WorkspaceRoot: dir}); err != nil {
		t.Fatal(err)
	}
	if !aigwacf.MCPServerRegistered(filepath.Join(dir, ".cursor/mcp.json"), "mcpServers", "aigw") {
		t.Fatal("MCP server not registered")
	}
	rep, err := a.RestrictNativeTools(ctx, aigwacf.EnforcementConfig{DisableNativeShell: true, DisableNativeWrite: true})
	if err != nil || !rep.Applied {
		t.Fatalf("restrict: %+v %v", rep, err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, ".cursor/hooks.json"))
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("hooks.json not valid JSON: %v", err)
	}
	if _, ok := doc["hooks"]; !ok {
		t.Fatalf("hooks.json missing hooks key: %s", data)
	}
}
