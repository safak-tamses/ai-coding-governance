package aigwexecution

import (
	"fmt"
	"os"

	aigwaudit "github.com/ai-coding-governance/aigw/crates/aigw-audit"
	aigwfilesystem "github.com/ai-coding-governance/aigw/crates/aigw-filesystem"
	aigwidentity "github.com/ai-coding-governance/aigw/crates/aigw-identity"
	aigwobservability "github.com/ai-coding-governance/aigw/crates/aigw-observability"
	aigwprocess "github.com/ai-coding-governance/aigw/crates/aigw-process"
)

// Config assembles a local runtime (data plane).
type Config struct {
	WorkspaceRoot string
	RepositoryID  string
	PolicyDir     string // directory of compiled *.json policies
	ProfilesFile  string // command-profiles JSON (optional)
	AuditPath     string
	Device        aigwidentity.Device
	Provider      string
	AgentVersion  string
	SessionID     string
}

// Build wires the policy engine, brokers, identity and audit into a Router.
func Build(cfg Config) (*Router, error) {
	fs, err := aigwfilesystem.NewBroker(cfg.WorkspaceRoot)
	if err != nil {
		return nil, fmt.Errorf("workspace: %w", err)
	}

	// BuildEngine wires builtins + connector validators; shared with the CI gate
	// so local and CI validation behave identically (master plan §14.5).
	engine, err := BuildEngine(cfg.PolicyDir)
	if err != nil {
		return nil, fmt.Errorf("policies: %w", err)
	}

	var proc *aigwprocess.Registry
	if cfg.ProfilesFile != "" {
		data, err := os.ReadFile(cfg.ProfilesFile)
		if err != nil {
			return nil, fmt.Errorf("profiles: %w", err)
		}
		proc, err = aigwprocess.LoadRegistry(data)
		if err != nil {
			return nil, fmt.Errorf("profiles: %w", err)
		}
	} else {
		proc = aigwprocess.NewRegistry(nil)
	}

	audit, err := aigwaudit.Open(cfg.AuditPath)
	if err != nil {
		return nil, fmt.Errorf("audit: %w", err)
	}

	res := aigwidentity.NewResolver(cfg.Device)
	ws, err := res.RegisterWorkspace(fs.Root(), cfg.RepositoryID)
	if err != nil {
		return nil, fmt.Errorf("identity: %w", err)
	}
	identCtx, err := res.Resolve(fs.Root())
	if err != nil {
		return nil, err
	}
	_ = ws

	var tracing *aigwobservability.Tracing
	if os.Getenv("AIGW_OTEL") != "" {
		tracing, _ = aigwobservability.NewStderrTracing()
	}

	return &Router{
		Engine:       engine,
		FS:           fs,
		Proc:         proc,
		Git:          NewGitBroker(fs.Root()),
		Audit:        audit,
		Metrics:      aigwobservability.NewMetrics(),
		Tracing:      tracing,
		Identity:     identCtx,
		Provider:     cfg.Provider,
		AgentVersion: cfg.AgentVersion,
		SessionID:    cfg.SessionID,
	}, nil
}
