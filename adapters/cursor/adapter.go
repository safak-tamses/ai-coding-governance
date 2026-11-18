// Package cursor is the native agent adapter for Cursor (master plan §4, §6 P1).
// It registers the gateway as an MCP server (.cursor/mcp.json) AND installs
// Cursor Hooks (.cursor/hooks.json) that route shell/edit interception through
// the gateway, which raises enforcement to E2 (native hook mechanism).
package cursor

import (
	aigwacf "github.com/ai-coding-governance/aigw/crates/aigw-agent-acf"
	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

const ID = "cursor"

// New builds the Cursor adapter.
func New() *aigwacf.MCPAdapter {
	return aigwacf.NewMCPAdapter(aigwacf.MCPAdapter{
		AdapterID:       ID,
		DetectBins:      []string{"cursor"},
		DetectDirs:      []string{".cursor"},
		MCPConfigRel:    ".cursor/mcp.json",
		MCPContainerKey: "mcpServers",
		RestrictFn:      restrict,
		Manifest: aigwacf.CapabilityManifest{
			AdapterID:      ID,
			AdapterVersion: "0.1.0",
			Capabilities:   map[string]bool{"mcp_client": true, "before_tool_event": true, "native_tool_restriction": true},
			Coverage: map[string]aigwacf.Coverage{
				"file_write":      aigwacf.CoverageEnforced,
				"shell_execution": aigwacf.CoverageEnforced,
				"git_operations":  aigwacf.CoveragePartial,
				"external_mcp":    aigwacf.CoveragePartial,
			},
			EnforcementLevel: aigwcore.EnforcementLevelE2,
		},
	})
}

// restrict writes .cursor/hooks.json so Cursor routes shell execution and file
// edits through the gateway before they run (Cursor Hooks).
func restrict(projectDir string, _ aigwacf.EnforcementConfig) (aigwacf.EnforcementReport, error) {
	path := projectDir + "/.cursor/hooks.json"
	bak, err := aigwacf.BackupFile(path)
	if err != nil {
		return aigwacf.EnforcementReport{}, err
	}
	doc, err := aigwacf.ReadJSONObject(path)
	if err != nil {
		return aigwacf.EnforcementReport{}, err
	}
	doc["version"] = 1
	hook := []any{map[string]any{"command": "gateway-agent", "args": []string{"hook"}}}
	doc["hooks"] = map[string]any{
		"beforeShellExecution": hook,
		"beforeApplyPatch":     hook,
		"beforeReadFile":       hook,
	}
	if err := aigwacf.WriteJSONObject(path, doc); err != nil {
		return aigwacf.EnforcementReport{}, err
	}
	rep := aigwacf.EnforcementReport{Applied: true, AchievedLevel: aigwcore.EnforcementLevelE2}
	rep.Notes = append(rep.Notes, "installed Cursor hooks routing shell/edit/read through the gateway at "+path)
	if bak != "" {
		rep.Notes = append(rep.Notes, "backup: "+bak)
	}
	return rep, nil
}
