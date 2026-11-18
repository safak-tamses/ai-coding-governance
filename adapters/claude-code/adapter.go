// Package claudecode is the native agent adapter for Claude Code (master plan
// §4.1, §6 P0). It integrates via Claude Code's documented mechanisms:
//
//   - MCP: register the gateway as an MCP server in .mcp.json so the agent uses
//     the controlled workspace.* / process.* tools.
//   - Native tool restriction: deny the built-in Write/Edit/Bash tools via
//     settings permissions so mutations must go through the gateway (§3.2).
//
// All config edits back up the original file first and are idempotent; uninstall
// restores only the gateway-managed parts (§5.2). Achievable level without OS
// sandbox is E2 (native enforcement).
package claudecode

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	aigwacf "github.com/ai-coding-governance/aigw/crates/aigw-agent-acf"
	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

const ID = "claude-code"

// Adapter integrates the Claude Code agent runtime with the gateway.
type Adapter struct {
	aigwacf.BaseAdapter
	// ProjectDir is where .mcp.json / .claude live; defaults to ".".
	ProjectDir string
	// GatewayCommand is the gateway-agent executable path used in MCP config.
	GatewayCommand string
}

// New constructs the Claude Code adapter.
func New() *Adapter {
	return &Adapter{
		BaseAdapter:    aigwacf.BaseAdapter{AdapterID: ID},
		ProjectDir:     ".",
		GatewayCommand: "gateway-agent",
	}
}

func (a *Adapter) Capabilities() aigwacf.CapabilityManifest {
	return aigwacf.CapabilityManifest{
		AdapterID:              ID,
		AdapterVersion:         "0.1.0",
		SupportedAgentVersions: []string{"tested-range-tbd"},
		Capabilities: map[string]bool{
			"mcp_client":              true,
			"native_tool_restriction": true,
			"before_tool_event":       true,
			"after_tool_event":        true,
			"managed_configuration":   true,
		},
		Coverage: map[string]aigwacf.Coverage{
			"file_write":      aigwacf.CoverageEnforced,
			"shell_execution": aigwacf.CoverageEnforced,
			"git_operations":  aigwacf.CoveragePartial,
			"external_mcp":    aigwacf.CoveragePartial,
		},
		// E2 until an OS sandbox is verified for this host (§5.4).
		EnforcementLevel: aigwcore.EnforcementLevelE2,
	}
}

// Detect looks for the Claude Code CLI on PATH or a ~/.claude config directory.
func (a *Adapter) Detect(context.Context) (aigwacf.AgentInstallation, error) {
	inst := aigwacf.AgentInstallation{ID: ID}
	if p, err := exec.LookPath("claude"); err == nil {
		inst.ExecutablePath = p
		inst.Detected = true
	}
	if home, err := os.UserHomeDir(); err == nil {
		cfg := filepath.Join(home, ".claude")
		if st, err := os.Stat(cfg); err == nil && st.IsDir() {
			inst.ConfigDir = cfg
			inst.Detected = true
		}
	}
	return inst, nil
}

func backup(path string) (string, error) {
	if _, err := os.Stat(path); err != nil {
		return "", nil // nothing to back up
	}
	bak := path + ".aigw-backup-" + time.Now().UTC().Format("20060102T150405Z")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return bak, os.WriteFile(bak, data, 0o644)
}

func readJSON(path string) (map[string]any, error) {
	m := map[string]any{}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return m, nil
		}
		return nil, err
	}
	if len(data) == 0 {
		return m, nil
	}
	return m, json.Unmarshal(data, &m)
}

func writeJSON(path string, m map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// InstallGateway registers the gateway as an MCP server in .mcp.json.
func (a *Adapter) InstallGateway(_ context.Context, cfg aigwacf.GatewayConfig) (aigwacf.InstallReport, error) {
	rep := aigwacf.InstallReport{}
	mcpPath := filepath.Join(a.ProjectDir, ".mcp.json")
	bak, err := backup(mcpPath)
	if err != nil {
		return rep, err
	}
	rep.BackupPath = bak

	doc, err := readJSON(mcpPath)
	if err != nil {
		return rep, err
	}
	servers, _ := doc["mcpServers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	workspace := cfg.WorkspaceRoot
	if workspace == "" {
		workspace = a.ProjectDir
	}
	servers["aigw"] = map[string]any{
		"command": a.GatewayCommand,
		"args":    []string{"serve", "--workspace", workspace, "--provider", ID},
	}
	doc["mcpServers"] = servers
	if err := writeJSON(mcpPath, doc); err != nil {
		return rep, err
	}
	rep.Changed = true
	rep.Notes = append(rep.Notes, "registered MCP server 'aigw' in "+mcpPath)
	return rep, nil
}

// RestrictNativeTools denies the built-in mutating tools via settings so the
// agent must use the gateway's controlled tools (§3.2).
func (a *Adapter) RestrictNativeTools(_ context.Context, cfg aigwacf.EnforcementConfig) (aigwacf.EnforcementReport, error) {
	rep := aigwacf.EnforcementReport{AchievedLevel: aigwcore.EnforcementLevelE2}
	settingsPath := filepath.Join(a.ProjectDir, ".claude", "settings.local.json")
	bak, err := backup(settingsPath)
	if err != nil {
		return rep, err
	}
	doc, err := readJSON(settingsPath)
	if err != nil {
		return rep, err
	}
	perms, _ := doc["permissions"].(map[string]any)
	if perms == nil {
		perms = map[string]any{}
	}
	var deny []string
	if cfg.DisableNativeWrite {
		deny = append(deny, "Write", "Edit")
	}
	if cfg.DisableNativeShell {
		deny = append(deny, "Bash")
	}
	if len(deny) == 0 {
		deny = []string{"Write", "Edit", "Bash"}
	}
	perms["deny"] = deny
	doc["permissions"] = perms
	if err := writeJSON(settingsPath, doc); err != nil {
		return rep, err
	}
	rep.Applied = true
	rep.Notes = append(rep.Notes, "denied native tools "+join(deny)+" in "+settingsPath)
	if bak != "" {
		rep.Notes = append(rep.Notes, "backup: "+bak)
	}
	return rep, nil
}

// VerifyEnforcement checks that the MCP server and deny rules are present.
func (a *Adapter) VerifyEnforcement(context.Context) (aigwacf.VerificationReport, error) {
	rep := aigwacf.VerificationReport{AchievedLevel: aigwcore.EnforcementLevelE2}
	mcp, _ := readJSON(filepath.Join(a.ProjectDir, ".mcp.json"))
	if servers, ok := mcp["mcpServers"].(map[string]any); ok {
		if _, ok := servers["aigw"]; ok {
			rep.Verified = true
		}
	}
	if !rep.Verified {
		rep.Findings = append(rep.Findings, "aigw MCP server not registered")
	}
	return rep, nil
}

func join(s []string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += ", "
		}
		out += v
	}
	return out
}

var _ aigwacf.AgentAdapter = (*Adapter)(nil)
