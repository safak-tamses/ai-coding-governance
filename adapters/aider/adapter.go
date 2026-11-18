// Package aider is the native agent adapter for Aider (master plan §4.4, §6 P2).
//
// Aider has no MCP/native-tool-restriction surface, so it is integrated via the
// Runtime Wrapper: `aigw run --agent aider` launches it inside the controlled
// workspace with OS sandbox + process broker. Enforcement therefore comes from
// the wrapper/sandbox, not from agent config.
package aider

import (
	aigwacf "github.com/ai-coding-governance/aigw/crates/aigw-agent-acf"
	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

const ID = "aider"

func New() *aigwacf.MCPAdapter {
	return aigwacf.NewMCPAdapter(aigwacf.MCPAdapter{
		AdapterID:    ID,
		DetectBins:   []string{"aider"},
		MCPConfigRel: "", // runtime-wrapper only
		Manifest: aigwacf.CapabilityManifest{
			AdapterID:        ID,
			AdapterVersion:   "0.1.0",
			Capabilities:     map[string]bool{"runtime_wrapper": true},
			Coverage:         map[string]aigwacf.Coverage{"file_write": aigwacf.CoverageEnforced, "shell_execution": aigwacf.CoverageEnforced},
			EnforcementLevel: aigwcore.EnforcementLevelE3, // via wrapper + OS sandbox
		},
	})
}
