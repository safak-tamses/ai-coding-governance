package aigwacf

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

// MCPAdapter is a reusable native adapter for agents that consume MCP servers
// from a JSON config file. Concrete adapters configure it with their own config
// path, container key and detection hints, so each adapter package stays small
// while performing real, idempotent, backup-first config edits (master plan
// §4.1, §4.2, §5.2).
type MCPAdapter struct {
	AdapterID       string
	ProjectDir      string
	GatewayCommand  string
	DetectBins      []string // executables that indicate the agent is installed
	DetectDirs      []string // home-relative config dirs that indicate install
	MCPConfigRel    string   // project-relative MCP config path ("" => wrapper-only)
	MCPContainerKey string   // e.g. "mcpServers" or "context_servers"
	Manifest        CapabilityManifest
	// RestrictFn applies native-tool restriction when the agent supports it.
	// nil means the agent exposes no supported restriction mechanism, which is
	// reported honestly rather than claimed.
	RestrictFn func(projectDir string, cfg EnforcementConfig) (EnforcementReport, error)
}

// NewMCPAdapter sets sensible defaults.
func NewMCPAdapter(a MCPAdapter) *MCPAdapter {
	if a.ProjectDir == "" {
		a.ProjectDir = "."
	}
	if a.GatewayCommand == "" {
		a.GatewayCommand = "gateway-agent"
	}
	if a.MCPContainerKey == "" {
		a.MCPContainerKey = "mcpServers"
	}
	if a.Manifest.AdapterID == "" {
		a.Manifest = Unverified(a.AdapterID)
	}
	return &a
}

func (a *MCPAdapter) ID() string                       { return a.AdapterID }
func (a *MCPAdapter) Capabilities() CapabilityManifest { return a.Manifest }

func (a *MCPAdapter) Detect(context.Context) (AgentInstallation, error) {
	inst := AgentInstallation{ID: a.AdapterID}
	for _, bin := range a.DetectBins {
		if p, err := exec.LookPath(bin); err == nil {
			inst.ExecutablePath = p
			inst.Detected = true
			break
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		for _, d := range a.DetectDirs {
			if st, err := os.Stat(filepath.Join(home, d)); err == nil && st.IsDir() {
				inst.ConfigDir = filepath.Join(home, d)
				inst.Detected = true
				break
			}
		}
	}
	return inst, nil
}

func (a *MCPAdapter) InspectVersion(_ context.Context, inst AgentInstallation) (AgentVersion, error) {
	if inst.ExecutablePath == "" {
		return AgentVersion{}, aigwcore.ErrNotImplemented
	}
	out, err := exec.Command(inst.ExecutablePath, "--version").Output()
	if err != nil {
		return AgentVersion{Raw: "unknown"}, nil
	}
	return AgentVersion{Raw: trimLine(string(out))}, nil
}

func (a *MCPAdapter) InstallGateway(_ context.Context, cfg GatewayConfig) (InstallReport, error) {
	rep := InstallReport{}
	if a.MCPConfigRel == "" {
		rep.Notes = append(rep.Notes, a.AdapterID+": no MCP config surface; enforcement is via runtime wrapper (`aigw run`) + OS sandbox")
		return rep, nil
	}
	workspace := cfg.WorkspaceRoot
	if workspace == "" {
		workspace = a.ProjectDir
	}
	path := filepath.Join(a.ProjectDir, a.MCPConfigRel)
	bak, err := InstallMCPServer(path, a.MCPContainerKey, "aigw",
		MCPServerEntry(a.GatewayCommand, workspace, a.AdapterID))
	if err != nil {
		return rep, err
	}
	rep.Changed = true
	rep.BackupPath = bak
	rep.Notes = append(rep.Notes, "registered MCP server 'aigw' in "+path+" under "+a.MCPContainerKey)
	return rep, nil
}

func (a *MCPAdapter) RestrictNativeTools(_ context.Context, cfg EnforcementConfig) (EnforcementReport, error) {
	if a.RestrictFn != nil {
		return a.RestrictFn(a.ProjectDir, cfg)
	}
	return EnforcementReport{
		Applied:       false,
		AchievedLevel: a.Manifest.EnforcementLevel,
		Notes: []string{
			a.AdapterID + ": no supported native-tool restriction mechanism; " +
				"enforcement relies on the controlled MCP tools plus OS sandbox/wrapper (see capability coverage).",
		},
	}, nil
}

func (a *MCPAdapter) VerifyEnforcement(context.Context) (VerificationReport, error) {
	rep := VerificationReport{AchievedLevel: a.Manifest.EnforcementLevel}
	if a.MCPConfigRel == "" {
		rep.Verified = true // wrapper-based; nothing to verify in agent config
		return rep, nil
	}
	path := filepath.Join(a.ProjectDir, a.MCPConfigRel)
	rep.Verified = MCPServerRegistered(path, a.MCPContainerKey, "aigw")
	if !rep.Verified {
		rep.Findings = append(rep.Findings, "aigw MCP server not registered in "+path)
	}
	return rep, nil
}

func (a *MCPAdapter) UninstallGateway(context.Context) (UninstallReport, error) {
	rep := UninstallReport{}
	if a.MCPConfigRel == "" {
		rep.Restored = true
		return rep, nil
	}
	path := filepath.Join(a.ProjectDir, a.MCPConfigRel)
	doc, err := ReadJSONObject(path)
	if err != nil {
		return rep, err
	}
	if servers, ok := doc[a.MCPContainerKey].(map[string]any); ok {
		delete(servers, "aigw")
		if err := WriteJSONObject(path, doc); err != nil {
			return rep, err
		}
		rep.Restored = true
		rep.Notes = append(rep.Notes, "removed MCP server 'aigw' from "+path)
	}
	return rep, nil
}

func trimLine(s string) string {
	for i, r := range s {
		if r == '\n' || r == '\r' {
			return s[:i]
		}
	}
	return s
}

var _ AgentAdapter = (*MCPAdapter)(nil)
