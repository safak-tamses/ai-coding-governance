// Package codex is the native agent adapter for OpenAI Codex (master plan §4,
// §6 P1). Codex configures MCP servers via config.toml ([mcp_servers.NAME]), so
// this adapter writes a real TOML block (idempotent, backup-first) rather than
// JSON. Enforcement is E2 (native MCP configuration); a future SDK/app-server
// bridge adds tool-approval interception.
package codex

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	aigwacf "github.com/ai-coding-governance/aigw/crates/aigw-agent-acf"
	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

const ID = "codex"

// Adapter integrates the Codex agent runtime.
type Adapter struct {
	aigwacf.BaseAdapter
	ProjectDir     string
	GatewayCommand string
}

// New builds the Codex adapter.
func New() *Adapter {
	return &Adapter{
		BaseAdapter:    aigwacf.BaseAdapter{AdapterID: ID},
		ProjectDir:     ".",
		GatewayCommand: "gateway-agent",
	}
}

func (a *Adapter) Capabilities() aigwacf.CapabilityManifest {
	return aigwacf.CapabilityManifest{
		AdapterID:      ID,
		AdapterVersion: "0.1.0",
		Capabilities:   map[string]bool{"mcp_client": true, "managed_configuration": true},
		Coverage: map[string]aigwacf.Coverage{
			"file_write":      aigwacf.CoveragePartial,
			"shell_execution": aigwacf.CoveragePartial,
		},
		EnforcementLevel: aigwcore.EnforcementLevelE2,
	}
}

func (a *Adapter) Detect(context.Context) (aigwacf.AgentInstallation, error) {
	inst := aigwacf.AgentInstallation{ID: ID}
	if home, err := os.UserHomeDir(); err == nil {
		if st, err := os.Stat(filepath.Join(home, ".codex")); err == nil && st.IsDir() {
			inst.ConfigDir = filepath.Join(home, ".codex")
			inst.Detected = true
		}
	}
	return inst, nil
}

const tomlBlockHeader = "[mcp_servers.aigw]"

func (a *Adapter) tomlPath() string { return filepath.Join(a.ProjectDir, ".codex", "config.toml") }

func (a *Adapter) tomlBlock(workspace string) string {
	return tomlBlockHeader + "\n" +
		"command = \"" + a.GatewayCommand + "\"\n" +
		"args = [\"serve\", \"--workspace\", \"" + workspace + "\", \"--provider\", \"codex\"]\n"
}

// InstallGateway appends the [mcp_servers.aigw] block to config.toml if absent.
func (a *Adapter) InstallGateway(_ context.Context, cfg aigwacf.GatewayConfig) (aigwacf.InstallReport, error) {
	rep := aigwacf.InstallReport{}
	path := a.tomlPath()
	workspace := cfg.WorkspaceRoot
	if workspace == "" {
		workspace = a.ProjectDir
	}
	existing, _ := os.ReadFile(path)
	if strings.Contains(string(existing), tomlBlockHeader) {
		rep.Notes = append(rep.Notes, "codex MCP block already present in "+path)
		return rep, nil // idempotent
	}
	bak, err := aigwacf.BackupFile(path)
	if err != nil {
		return rep, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return rep, err
	}
	content := string(existing)
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += "\n" + a.tomlBlock(workspace)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return rep, err
	}
	rep.Changed = true
	rep.BackupPath = bak
	rep.Notes = append(rep.Notes, "wrote "+tomlBlockHeader+" to "+path)
	return rep, nil
}

func (a *Adapter) VerifyEnforcement(context.Context) (aigwacf.VerificationReport, error) {
	rep := aigwacf.VerificationReport{AchievedLevel: aigwcore.EnforcementLevelE2}
	data, _ := os.ReadFile(a.tomlPath())
	rep.Verified = strings.Contains(string(data), tomlBlockHeader)
	if !rep.Verified {
		rep.Findings = append(rep.Findings, "codex MCP block not found in "+a.tomlPath())
	}
	return rep, nil
}

func (a *Adapter) UninstallGateway(context.Context) (aigwacf.UninstallReport, error) {
	rep := aigwacf.UninstallReport{}
	path := a.tomlPath()
	data, err := os.ReadFile(path)
	if err != nil {
		return rep, nil
	}
	lines := strings.Split(string(data), "\n")
	var out []string
	skip := false
	for _, ln := range lines {
		if strings.TrimSpace(ln) == tomlBlockHeader {
			skip = true
			continue
		}
		if skip {
			// end of block on blank line or next [section]
			if strings.TrimSpace(ln) == "" || strings.HasPrefix(strings.TrimSpace(ln), "[") {
				skip = false
			} else {
				continue
			}
		}
		out = append(out, ln)
	}
	if err := os.WriteFile(path, []byte(strings.Join(out, "\n")), 0o644); err != nil {
		return rep, err
	}
	rep.Restored = true
	rep.Notes = append(rep.Notes, "removed "+tomlBlockHeader+" from "+path)
	return rep, nil
}

var _ aigwacf.AgentAdapter = (*Adapter)(nil)
