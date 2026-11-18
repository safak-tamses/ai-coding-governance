package aigwpolicy

import (
	"context"
	"path/filepath"
	"sort"
	"strings"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
	aigwvalidation "github.com/ai-coding-governance/aigw/crates/aigw-validation"
)

// Engine evaluates canonical requests against loaded policies using the
// validation runtime. Decisions are deterministic (ADR-006).
type Engine struct {
	policies []*Policy
	vr       *aigwvalidation.Runtime
}

// NewEngine builds an engine from policies and a validator runtime.
func NewEngine(policies []*Policy, vr *aigwvalidation.Runtime) *Engine {
	// Stable order: scope level then id, so precedence is deterministic.
	sort.SliceStable(policies, func(i, j int) bool {
		if policies[i].ScopeLevel != policies[j].ScopeLevel {
			return policies[i].ScopeLevel < policies[j].ScopeLevel
		}
		return policies[i].Metadata.ID < policies[j].Metadata.ID
	})
	return &Engine{policies: policies, vr: vr}
}

// languageForResource infers a language tag from a file extension.
func languageForResource(resource string) string {
	switch strings.ToLower(filepath.Ext(resource)) {
	case ".java":
		return "java"
	case ".kt":
		return "kotlin"
	case ".ts", ".tsx":
		return "typescript"
	case ".js", ".jsx":
		return "javascript"
	case ".py":
		return "python"
	case ".go":
		return "go"
	case ".xml":
		return "xml" // e.g. pom.xml dependency checks
	default:
		return ""
	}
}

func scopeMatches(s Scope, resource string) bool {
	if len(s.Languages) == 0 {
		return true
	}
	lang := languageForResource(resource)
	for _, l := range s.Languages {
		if l == "*" || l == lang {
			return true
		}
		// pom.xml / dependency manifests are evaluated under their language pack
		if l == "java" && strings.HasSuffix(strings.ToLower(resource), "pom.xml") {
			return true
		}
	}
	return false
}

// decisionRank orders outcomes for precedence. Higher wins.
func decisionRank(d aigwcore.Decision) int {
	switch d {
	case aigwcore.DecisionDeny:
		return 4
	case aigwcore.DecisionApprovalRequired:
		return 3
	case aigwcore.DecisionTransform:
		return 2
	case aigwcore.DecisionAllow:
		return 1
	default:
		return 0
	}
}

// contentFromRequest extracts the artifact text a validator should inspect.
func contentFromRequest(req aigwcore.CanonicalRequest) []byte {
	for _, k := range []string{"content", "new_content", "patch", "text"} {
		if v, ok := req.Arguments[k]; ok {
			if s, ok := v.(string); ok {
				return []byte(s)
			}
		}
	}
	return nil
}

func ruleDecision(a Action) aigwcore.Decision {
	if a.Decision != "" {
		return a.Decision
	}
	if a.Mode == aigwcore.EnforcementModeRemediate {
		return aigwcore.DecisionDeny // failing a remediate rule blocks until fixed
	}
	return aigwcore.DecisionDeny
}

// Evaluate runs all rules matching the request's trigger/operation/scope and
// returns the aggregated canonical decision (master plan §9.4, §9.6, §18.2).
//
// A critical-severity DENY is final and cannot be overridden by any lower
// outcome (§9.6).
func (e *Engine) Evaluate(ctx context.Context, req aigwcore.CanonicalRequest, trigger aigwcore.Trigger) aigwcore.DecisionResponse {
	resp := aigwcore.DecisionResponse{
		RequestID:   req.RequestID,
		Decision:    aigwcore.DecisionAllow, // default-allow only if no rule objects
		Obligations: []aigwcore.Obligation{},
	}
	bestRank := decisionRank(aigwcore.DecisionAllow)
	criticalDeny := false
	content := contentFromRequest(req)
	matchedAny := false

	for _, p := range e.policies {
		if !scopeMatches(p.Spec.Scope, req.Resource) {
			continue
		}
		for _, r := range p.Spec.Rules {
			if r.Trigger != trigger {
				continue
			}
			if r.Operation != "" && r.Operation != req.Operation {
				continue
			}
			matchedAny = true

			vc := aigwvalidation.ValidationContext{
				Request:  req,
				Resource: req.Resource,
				Content:  content,
				RuleID:   r.ID,
				Params:   mergeParams(r.Validator),
			}
			res, _ := e.vr.Run(ctx, r.Validator.Type, vc)
			if res.Passed {
				continue // this rule is satisfied -> contributes ALLOW
			}

			if criticalDeny {
				continue // a critical DENY is already final (§9.6)
			}
			d := ruleDecision(r.Action)
			if decisionRank(d) > bestRank { // strictly higher: first-highest wins
				bestRank = decisionRank(d)
				resp.Decision = d
				resp.PolicyID = p.Metadata.ID
				resp.PolicyVersion = p.Metadata.Version
				resp.RuleID = r.ID
				resp.Severity = r.Severity
				resp.Reason = firstFindingMessage(res)
				resp.Feedback = strings.TrimSpace(r.Action.Feedback)
				resp.AuditRequired = true
				resp.Obligations = resp.Obligations[:0]
				if r.Action.Mode == aigwcore.EnforcementModeRemediate {
					resp.Obligations = append(resp.Obligations, aigwcore.Obligation{
						Type:  aigwcore.ObligationType("REMEDIATE"),
						Level: itoa(r.Action.MaxAttempts),
					})
				}
			}
			if d == aigwcore.DecisionDeny && r.Severity == aigwcore.SeverityCritical {
				criticalDeny = true
			}
		}
	}

	// ALLOW outcomes still carry audit + post-execution validation obligations.
	if resp.Decision == aigwcore.DecisionAllow {
		resp.AuditRequired = true
		if matchedAny {
			resp.Obligations = append(resp.Obligations, aigwcore.Obligation{
				Type: aigwcore.ObligationAudit, Level: "FULL",
			})
		}
	}
	return resp
}

func firstFindingMessage(res aigwvalidation.ValidationResult) string {
	if len(res.Findings) > 0 {
		return res.Findings[0].Message
	}
	return ""
}

// mergeParams flattens a few well-known validator fields into the params map so
// builtins can read them uniformly.
func mergeParams(v ValidatorSpec) map[string]any {
	m := map[string]any{}
	for k, val := range v.Params {
		m[k] = val
	}
	if v.Rule != "" {
		m["rule"] = v.Rule
	}
	if v.Engine != "" {
		m["engine"] = v.Engine
	}
	return m
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
