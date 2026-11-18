// Package registry aggregates every built agent adapter so the CLI and
// control-plane can enumerate the supported catalog without importing each
// adapter individually. Adding an adapter here is the only code change needed
// to surface it (Phase 1 acceptance: core stays untouched).
package registry

import (
	aigwacf "github.com/ai-coding-governance/aigw/crates/aigw-agent-acf"

	aider "github.com/ai-coding-governance/aigw/adapters/aider"
	claudecode "github.com/ai-coding-governance/aigw/adapters/claude-code"
	cline "github.com/ai-coding-governance/aigw/adapters/cline"
	codex "github.com/ai-coding-governance/aigw/adapters/codex"
	continueadapter "github.com/ai-coding-governance/aigw/adapters/continue"
	copilotcli "github.com/ai-coding-governance/aigw/adapters/copilot-cli"
	cursor "github.com/ai-coding-governance/aigw/adapters/cursor"
	customagent "github.com/ai-coding-governance/aigw/adapters/custom-agent"
	geminicli "github.com/ai-coding-governance/aigw/adapters/gemini-cli"
	openhands "github.com/ai-coding-governance/aigw/adapters/openhands"
	zedacp "github.com/ai-coding-governance/aigw/adapters/zed-acp"
)

// All returns one instance of every known adapter.
func All() []aigwacf.AgentAdapter {
	return []aigwacf.AgentAdapter{
		claudecode.New(),
		copilotcli.New(),
		continueadapter.New(),
		cursor.New(),
		geminicli.New(),
		cline.New(),
		codex.New(),
		aider.New(),
		openhands.New(),
		zedacp.New(),
		customagent.New(),
	}
}

// Find returns the adapter with the given id.
func Find(id string) (aigwacf.AgentAdapter, bool) {
	for _, a := range All() {
		if a.ID() == id {
			return a, true
		}
	}
	return nil, false
}
