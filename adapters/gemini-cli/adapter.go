// Package geminicli is the native agent adapter for Gemini CLI (master plan §4,
// §6 P1). It registers the gateway as an MCP server and uses Gemini CLI's
// settings (excludeTools) to disable the built-in mutating tools, so mutations
// must flow through the controlled MCP tools — enforcement E2.
package geminicli

import (
	aigwacf "github.com/ai-coding-governance/aigw/crates/aigw-agent-acf"
	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

const ID = "gemini-cli"

// New builds the Gemini CLI adapter.
func New() *aigwacf.MCPAdapter {
	return aigwacf.NewMCPAdapter(aigwacf.MCPAdapter{
		AdapterID:       ID,
		DetectBins:      []string{"gemini"},
		DetectDirs:      []string{".gemini"},
		MCPConfigRel:    ".gemini/settings.json",
		MCPContainerKey: "mcpServers",
		RestrictFn:      restrict,
		Manifest: aigwacf.CapabilityManifest{
			AdapterID:      ID,
			AdapterVersion: "0.1.0",
			Capabilities:   map[string]bool{"mcp_client": true, "native_tool_restriction": true},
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

// restrict sets excludeTools in .gemini/settings.json to disable the native
// shell/write/replace tools (Gemini CLI supports tool exclusion).
func restrict(projectDir string, _ aigwacf.EnforcementConfig) (aigwacf.EnforcementReport, error) {
	path := projectDir + "/.gemini/settings.json"
	bak, err := aigwacf.BackupFile(path)
	if err != nil {
		return aigwacf.EnforcementReport{}, err
	}
	doc, err := aigwacf.ReadJSONObject(path)
	if err != nil {
		return aigwacf.EnforcementReport{}, err
	}
	doc["excludeTools"] = []string{"run_shell_command", "write_file", "replace"}
	if err := aigwacf.WriteJSONObject(path, doc); err != nil {
		return aigwacf.EnforcementReport{}, err
	}
	rep := aigwacf.EnforcementReport{Applied: true, AchievedLevel: aigwcore.EnforcementLevelE2}
	rep.Notes = append(rep.Notes, "excluded native tools (run_shell_command, write_file, replace) in "+path)
	if bak != "" {
		rep.Notes = append(rep.Notes, "backup: "+bak)
	}
	return rep, nil
}
