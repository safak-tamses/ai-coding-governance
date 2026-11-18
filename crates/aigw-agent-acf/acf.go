// Package aigwacf is the Agent Compatibility Framework: the provider-neutral
// contract that turns each agent's bespoke integration surface (hooks,
// permissions, managed settings, MCP, SDK) into one common adapter interface
// plus a machine-readable, test-verified capability manifest (master plan §5).
//
// A new agent is added by implementing AgentAdapter in a new package under
// adapters/ — without changing core code (Phase 1 acceptance criterion).
package aigwacf

import (
	"context"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

// AgentInstallation describes a detected agent on the machine.
type AgentInstallation struct {
	ID             string
	ExecutablePath string
	ConfigDir      string
	Detected       bool
}

// AgentVersion is a resolved, testable version of an agent.
type AgentVersion struct {
	Raw      string
	Semantic string
	Tested   bool
}

// GatewayConfig is the input to install the gateway integration for an agent
// (MCP endpoint, managed-config path, tool allow/deny, …).
type GatewayConfig struct {
	MCPEndpoint   string
	WorkspaceRoot string
	ManagedConfig bool
}

// EnforcementConfig drives native-tool restriction.
type EnforcementConfig struct {
	DisableNativeWrite bool
	DisableNativeShell bool
	TargetLevel        aigwcore.EnforcementLevel
}

// Reports returned by lifecycle operations. Real implementations must record
// config backups, idempotency and rollback details (master plan §5.2).
type (
	InstallReport struct {
		Changed    bool
		BackupPath string
		Notes      []string
	}
	EnforcementReport struct {
		Applied       bool
		AchievedLevel aigwcore.EnforcementLevel
		Notes         []string
	}
	VerificationReport struct {
		Verified      bool
		AchievedLevel aigwcore.EnforcementLevel
		Findings      []string
	}
	UninstallReport struct {
		Restored bool
		Notes    []string
	}
)

// Coverage reports the enforcement status of one operation class.
type Coverage string

const (
	CoverageEnforced    Coverage = "enforced"
	CoveragePartial     Coverage = "partial"
	CoverageUnsupported Coverage = "unsupported"
	CoverageUnknown     Coverage = "unknown"
)

// CapabilityManifest is the machine-readable, conformance-verified capability
// declaration for an adapter (master plan §5.3). Values MUST come from the
// conformance suite, not from the adapter author's claim.
type CapabilityManifest struct {
	AdapterID              string                    `json:"adapter_id"`
	AdapterVersion         string                    `json:"adapter_version"`
	SupportedAgentVersions []string                  `json:"supported_agent_versions"`
	Capabilities           map[string]bool           `json:"capabilities"`
	Coverage               map[string]Coverage       `json:"coverage"`
	EnforcementLevel       aigwcore.EnforcementLevel `json:"enforcement_level"`
	LastVerifiedAt         string                    `json:"last_verified_at"`
	VerifiedAgentVersion   string                    `json:"verified_agent_version"`
}

// Unverified returns a conservative manifest for an adapter that has not yet
// passed its conformance suite: lowest enforcement level, everything unknown.
func Unverified(adapterID string) CapabilityManifest {
	return CapabilityManifest{
		AdapterID:        adapterID,
		EnforcementLevel: aigwcore.EnforcementLevelE0,
		Capabilities:     map[string]bool{},
		Coverage: map[string]Coverage{
			"file_write":      CoverageUnknown,
			"shell_execution": CoverageUnknown,
			"git_operations":  CoverageUnknown,
			"external_mcp":    CoverageUnknown,
		},
	}
}

// AgentAdapter is the provider-neutral contract every agent integration
// implements (master plan §5.2). Only genuinely supported operations should be
// reported as capable.
type AgentAdapter interface {
	ID() string
	Capabilities() CapabilityManifest
	Detect(ctx context.Context) (AgentInstallation, error)
	InspectVersion(ctx context.Context, inst AgentInstallation) (AgentVersion, error)
	InstallGateway(ctx context.Context, cfg GatewayConfig) (InstallReport, error)
	RestrictNativeTools(ctx context.Context, cfg EnforcementConfig) (EnforcementReport, error)
	VerifyEnforcement(ctx context.Context) (VerificationReport, error)
	UninstallGateway(ctx context.Context) (UninstallReport, error)
}

// BaseAdapter provides default "not implemented" behavior so a scaffold
// adapter can embed it and override only what it has implemented, while still
// satisfying the full AgentAdapter interface.
type BaseAdapter struct{ AdapterID string }

func (b BaseAdapter) ID() string                       { return b.AdapterID }
func (b BaseAdapter) Capabilities() CapabilityManifest { return Unverified(b.AdapterID) }
func (b BaseAdapter) Detect(context.Context) (AgentInstallation, error) {
	return AgentInstallation{}, aigwcore.ErrNotImplemented
}
func (b BaseAdapter) InspectVersion(context.Context, AgentInstallation) (AgentVersion, error) {
	return AgentVersion{}, aigwcore.ErrNotImplemented
}
func (b BaseAdapter) InstallGateway(context.Context, GatewayConfig) (InstallReport, error) {
	return InstallReport{}, aigwcore.ErrNotImplemented
}
func (b BaseAdapter) RestrictNativeTools(context.Context, EnforcementConfig) (EnforcementReport, error) {
	return EnforcementReport{}, aigwcore.ErrNotImplemented
}
func (b BaseAdapter) VerifyEnforcement(context.Context) (VerificationReport, error) {
	return VerificationReport{}, aigwcore.ErrNotImplemented
}
func (b BaseAdapter) UninstallGateway(context.Context) (UninstallReport, error) {
	return UninstallReport{}, aigwcore.ErrNotImplemented
}

// Ensure BaseAdapter satisfies the interface at compile time.
var _ AgentAdapter = BaseAdapter{}
