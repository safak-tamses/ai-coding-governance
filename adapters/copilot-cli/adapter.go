// Package copilotcli is the native agent adapter for GitHub Copilot CLI (master plan §4, §6).
//
// İlk entegrasyon yaklaşımı: Policy hooks + MCP + restricted tools
//
// It registers the gateway as an MCP server in the agent's own config
// (idempotent, backup-first) and reports an honest capability manifest: without
// a verified native-tool restriction mechanism the file_write/shell coverage is
// "partial" and the enforcement level is EnforcementLevelE1 (MCP controlled tools are
// provided, but native tools are not yet force-disabled on this agent).
package copilotcli

import (
	aigwacf "github.com/ai-coding-governance/aigw/crates/aigw-agent-acf"
	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

// ID of this adapter.
const ID = "copilot-cli"

// New builds the GitHub Copilot CLI adapter.
func New() *aigwacf.MCPAdapter {
	return aigwacf.NewMCPAdapter(aigwacf.MCPAdapter{
		AdapterID:       ID,
		DetectBins:      []string{"copilot"},
		DetectDirs:      []string{".copilot", ".config/github-copilot"},
		MCPConfigRel:    ".copilot/mcp-config.json",
		MCPContainerKey: "mcpServers",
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
