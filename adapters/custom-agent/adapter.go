// Package customagent is a runtime-wrapper template for bespoke CLI agents that
// have no native integration surface (master plan §4.4). Point `aigw run` at any
// CLI agent to launch it inside the controlled workspace + OS sandbox.
package customagent

import (
	aigwacf "github.com/ai-coding-governance/aigw/crates/aigw-agent-acf"
	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

const ID = "custom-agent"

func New() *aigwacf.MCPAdapter {
	return aigwacf.NewMCPAdapter(aigwacf.MCPAdapter{
		AdapterID:    ID,
		MCPConfigRel: "",
		Manifest: aigwacf.CapabilityManifest{
			AdapterID:        ID,
			AdapterVersion:   "0.1.0",
			Capabilities:     map[string]bool{"runtime_wrapper": true},
			EnforcementLevel: aigwcore.EnforcementLevelE1,
		},
	})
}
