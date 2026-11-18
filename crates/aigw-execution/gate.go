package aigwexecution

import (
	"context"
	"fmt"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
	aigwfilesystem "github.com/ai-coding-governance/aigw/crates/aigw-filesystem"
	aigwpolicy "github.com/ai-coding-governance/aigw/crates/aigw-policy"
	aigwvalidation "github.com/ai-coding-governance/aigw/crates/aigw-validation"

	checkstyle "github.com/ai-coding-governance/aigw/plugins/checkstyle"
	dependency "github.com/ai-coding-governance/aigw/plugins/dependency"
	jacoco "github.com/ai-coding-governance/aigw/plugins/jacoco"
	semgrep "github.com/ai-coding-governance/aigw/plugins/semgrep"
)

// BuildEngine assembles a policy engine with the full validator set from a
// directory of compiled JSON policies. It is shared by the daemon and the CI
// gate so local and CI validation use identical policy behavior (master plan
// §14.5 "local/CI policy parity").
func BuildEngine(policyDir string) (*aigwpolicy.Engine, error) {
	var policies []*aigwpolicy.Policy
	if policyDir != "" {
		p, err := aigwpolicy.LoadDir(policyDir)
		if err != nil {
			return nil, err
		}
		policies = p
	}
	vr := aigwvalidation.RegisterBuiltins(aigwvalidation.NewRuntime())
	vr.Register("jacoco", jacoco.Plugin{})
	vr.Register("checkstyle", checkstyle.Plugin{})
	vr.Register("semgrep", semgrep.Plugin{})
	vr.Register("dependency_registry", dependency.Plugin{})
	return aigwpolicy.NewEngine(policies, vr), nil
}

// GateViolation is one file that failed the policy gate.
type GateViolation struct {
	File     string            `json:"file"`
	Decision aigwcore.Decision `json:"decision"`
	RuleID   string            `json:"rule_id"`
	Severity aigwcore.Severity `json:"severity"`
	Feedback string            `json:"feedback"`
}

// RunGate evaluates the given workspace-relative files against the engine as if
// each were an apply_patch, returning any non-ALLOW outcomes. This is the
// reusable CI/PR gate (master plan §14.5). It reads files through the workspace
// broker so path safety is enforced.
func RunGate(ctx context.Context, engine *aigwpolicy.Engine, workspaceRoot string, files []string) ([]GateViolation, error) {
	fs, err := aigwfilesystem.NewBroker(workspaceRoot)
	if err != nil {
		return nil, err
	}
	var out []GateViolation
	for _, f := range files {
		content, err := fs.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		req := aigwcore.CanonicalRequest{
			RequestID: "gate",
			Operation: aigwcore.OpWorkspaceApplyPatch,
			Resource:  f,
			Arguments: map[string]any{"content": string(content)},
		}
		d := engine.Evaluate(ctx, req, aigwcore.TriggerBeforeToolExecution)
		if d.Decision != aigwcore.DecisionAllow {
			out = append(out, GateViolation{
				File: f, Decision: d.Decision, RuleID: d.RuleID,
				Severity: d.Severity, Feedback: d.Feedback,
			})
		}
	}
	return out, nil
}
