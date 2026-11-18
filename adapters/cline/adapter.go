// Package cline is the native agent adapter for Cline (master plan §4, §6 P1).
// Cline runs as a VS Code extension and consumes MCP servers from
// .vscode/mcp.json (servers key). It has no hard native-tool-off switch, so
// RestrictNativeTools writes auto-approval settings that force manual approval
// of write/execute (advisory, E1) and documents that hard enforcement comes
// from the controlled MCP tools + OS sandbox.
package cline

import (
	aigwacf "github.com/ai-coding-governance/aigw/crates/aigw-agent-acf"
	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

const ID = "cline"

// New builds the Cline adapter.
func New() *aigwacf.MCPAdapter {
	return aigwacf.NewMCPAdapter(aigwacf.MCPAdapter{
		AdapterID:       ID,
		DetectDirs:      []string{".vscode"},
		MCPConfigRel:    ".vscode/mcp.json",
		MCPContainerKey: "servers",
		RestrictFn:      restrict,
		Manifest: aigwacf.CapabilityManifest{
			AdapterID:      ID,
			AdapterVersion: "0.1.0",
			Capabilities:   map[string]bool{"mcp_client": true},
			Coverage: map[string]aigwacf.Coverage{
				"file_write":      aigwacf.CoveragePartial,
				"shell_execution": aigwacf.CoveragePartial,
				"git_operations":  aigwacf.CoveragePartial,
				"external_mcp":    aigwacf.CoveragePartial,
			},
			EnforcementLevel: aigwcore.EnforcementLevelE1,
		},
	})
}

// restrict disables Cline's auto-approval so native write/execute require manual
// confirmation (advisory). Hard enforcement relies on the controlled MCP tools
// plus the OS sandbox.
func restrict(projectDir string, _ aigwacf.EnforcementConfig) (aigwacf.EnforcementReport, error) {
	path := projectDir + "/.vscode/settings.json"
	bak, err := aigwacf.BackupFile(path)
	if err != nil {
		return aigwacf.EnforcementReport{}, err
	}
	doc, err := aigwacf.ReadJSONObject(path)
	if err != nil {
		return aigwacf.EnforcementReport{}, err
	}
	doc["cline.autoApprove.execute"] = false
	doc["cline.autoApprove.write"] = false
	if err := aigwacf.WriteJSONObject(path, doc); err != nil {
		return aigwacf.EnforcementReport{}, err
	}
	rep := aigwacf.EnforcementReport{Applied: true, AchievedLevel: aigwcore.EnforcementLevelE1}
	rep.Notes = append(rep.Notes,
		"disabled Cline auto-approval for execute/write in "+path+" (advisory; hard enforcement via MCP + OS sandbox)")
	if bak != "" {
		rep.Notes = append(rep.Notes, "backup: "+bak)
	}
	return rep, nil
}
