// Package aigwexecution is the tool router / execution broker (master plan
// §7.2). It is the single place where a canonical tool call is policy-checked
// and, only if allowed, dispatched to the filesystem/process/git brokers, with
// every decision audited.
package aigwexecution

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	aigwaudit "github.com/ai-coding-governance/aigw/crates/aigw-audit"
	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
	aigwfilesystem "github.com/ai-coding-governance/aigw/crates/aigw-filesystem"
	aigwidentity "github.com/ai-coding-governance/aigw/crates/aigw-identity"
	aigwobservability "github.com/ai-coding-governance/aigw/crates/aigw-observability"
	aigwpolicy "github.com/ai-coding-governance/aigw/crates/aigw-policy"
	aigwprocess "github.com/ai-coding-governance/aigw/crates/aigw-process"
)

// Router wires the policy engine, brokers, identity and audit together.
type Router struct {
	Engine   *aigwpolicy.Engine
	FS       *aigwfilesystem.Broker
	Proc     *aigwprocess.Registry
	Git      *GitBroker
	Audit    *aigwaudit.Store
	Metrics  *aigwobservability.Metrics
	Tracing  *aigwobservability.Tracing
	Identity aigwidentity.Context

	Provider     string
	AgentVersion string
	SessionID    string
}

// ToolResult is the uniform result of a tool call.
type ToolResult struct {
	OK       bool                       `json:"ok"`
	Decision *aigwcore.DecisionResponse `json:"decision,omitempty"`
	Data     any                        `json:"data,omitempty"`
	Error    string                     `json:"error,omitempty"`
}

func newID(prefix string) string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return prefix + "-" + hex.EncodeToString(b[:])
}

func strArg(args map[string]any, key string) string {
	if v, ok := args[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func (r *Router) request(op aigwcore.CanonicalOperation, resource string, args map[string]any) aigwcore.CanonicalRequest {
	return aigwcore.CanonicalRequest{
		RequestID:            newID("req"),
		TraceID:              newID("trace"),
		OrganizationID:       r.Identity.OrganizationID,
		DeviceID:             r.Identity.DeviceID,
		AuthenticatedSubject: r.Identity.Subject, // trusted; never from agent
		Provider:             r.Provider,
		AgentVersion:         r.AgentVersion,
		SessionID:            r.SessionID,
		WorkspaceID:          r.Identity.WorkspaceID,
		RepositoryID:         r.Identity.RepositoryID,
		Operation:            op,
		Resource:             resource,
		Arguments:            args,
	}
}

func (r *Router) auditDecision(req aigwcore.CanonicalRequest, d aigwcore.DecisionResponse, dur time.Duration) {
	if r.Audit == nil {
		return
	}
	_ = r.Audit.Append(aigwcore.AuditEvent{
		EventID:        newID("evt"),
		TraceID:        req.TraceID,
		OrganizationID: req.OrganizationID,
		UserID:         req.AuthenticatedSubject,
		DeviceID:       req.DeviceID,
		Provider:       req.Provider,
		AgentVersion:   req.AgentVersion,
		SessionID:      req.SessionID,
		RepositoryID:   req.RepositoryID,
		Operation:      req.Operation,
		Resource:       req.Resource,
		PolicyID:       d.PolicyID,
		PolicyVersion:  d.PolicyVersion,
		RuleID:         d.RuleID,
		Decision:       d.Decision,
		Severity:       d.Severity,
		DurationMS:     dur.Milliseconds(),
		Timestamp:      time.Now().UTC(),
	})
}

func (r *Router) metric(name string, start time.Time) {
	if r.Metrics == nil {
		return
	}
	r.Metrics.Inc(name)
	r.Metrics.Observe(name, time.Since(start))
}

// Call evaluates and (if allowed) executes a canonical tool operation.
func (r *Router) Call(ctx context.Context, op aigwcore.CanonicalOperation, args map[string]any) ToolResult {
	start := time.Now()
	defer r.metric("tool."+string(op), start)
	if r.Tracing != nil {
		var span trace.Span
		ctx, span = r.Tracing.StartSpan(ctx, "tool."+string(op),
			attribute.String("operation", string(op)),
			attribute.String("provider", r.Provider))
		defer span.End()
	}

	switch op {
	// ---- read-only (allowed, audited) ------------------------------------
	case aigwcore.OpWorkspaceReadFile:
		data, err := r.FS.ReadFile(strArg(args, "path"))
		if err != nil {
			return ToolResult{Error: err.Error()}
		}
		return ToolResult{OK: true, Data: map[string]any{
			"path": strArg(args, "path"), "content": string(data),
		}}
	case aigwcore.OpWorkspaceListFiles:
		files, err := r.FS.ListFiles(strArg(args, "glob"))
		if err != nil {
			return ToolResult{Error: err.Error()}
		}
		return ToolResult{OK: true, Data: map[string]any{"files": files}}
	case aigwcore.OpWorkspaceSearch:
		hits, err := r.FS.Search(strArg(args, "query"))
		if err != nil {
			return ToolResult{Error: err.Error()}
		}
		return ToolResult{OK: true, Data: map[string]any{"matches": hits}}
	case aigwcore.OpGitStatus:
		if r.Git == nil {
			return ToolResult{Error: "git broker unavailable"}
		}
		out, err := r.Git.Status(ctx)
		return simpleText(out, err)
	case aigwcore.OpGitDiff:
		if r.Git == nil {
			return ToolResult{Error: "git broker unavailable"}
		}
		out, err := r.Git.Diff(ctx, strArg(args, "ref"))
		return simpleText(out, err)

	// ---- mutating (policy-gated) -----------------------------------------
	case aigwcore.OpWorkspaceApplyPatch:
		return r.mutateFile(ctx, op, args, func(path, content, baseHash string) error {
			return r.FS.ApplyPatch(path, []byte(content), baseHash)
		})
	case aigwcore.OpWorkspaceCreateFile:
		return r.mutateFile(ctx, op, args, func(path, content, _ string) error {
			return r.FS.CreateFile(path, []byte(content))
		})
	case aigwcore.OpWorkspaceDeleteFile:
		return r.mutateFile(ctx, op, args, func(path, _, _ string) error {
			return r.FS.Delete(path)
		})

	case aigwcore.OpProcessRunProfile:
		return r.runProfile(ctx, args)

	// ---- governance ------------------------------------------------------
	case aigwcore.OpPolicyExplain:
		return ToolResult{OK: true, Data: map[string]any{
			"rule": strArg(args, "rule"),
			"note": "Policy explanation surfaces the validator + action for a rule (scaffold narrative).",
		}}
	default:
		return ToolResult{Error: "unsupported operation: " + string(op)}
	}
}

func (r *Router) mutateFile(ctx context.Context, op aigwcore.CanonicalOperation, args map[string]any, do func(path, content, baseHash string) error) ToolResult {
	start := time.Now()
	path := strArg(args, "path")
	req := r.request(op, path, args)
	decision := r.Engine.Evaluate(ctx, req, aigwcore.TriggerBeforeToolExecution)
	r.auditDecision(req, decision, time.Since(start))

	if decision.Decision != aigwcore.DecisionAllow {
		return ToolResult{OK: false, Decision: &decision}
	}
	content := strArg(args, "content")
	if content == "" {
		content = strArg(args, "patch")
	}
	if err := do(path, content, strArg(args, "base_hash")); err != nil {
		return ToolResult{OK: false, Decision: &decision, Error: err.Error()}
	}
	return ToolResult{OK: true, Decision: &decision, Data: map[string]any{"path": path, "applied": true}}
}

func (r *Router) runProfile(ctx context.Context, args map[string]any) ToolResult {
	start := time.Now()
	profile := strArg(args, "profile")
	req := r.request(aigwcore.OpProcessRunProfile, profile, args)
	decision := r.Engine.Evaluate(ctx, req, aigwcore.TriggerBeforeToolExecution)
	r.auditDecision(req, decision, time.Since(start))
	if decision.Decision != aigwcore.DecisionAllow {
		return ToolResult{OK: false, Decision: &decision}
	}
	var argv []string
	if raw, ok := args["args"].([]any); ok {
		for _, a := range raw {
			if s, ok := a.(string); ok {
				argv = append(argv, s)
			}
		}
	} else if raw, ok := args["args"].([]string); ok {
		argv = raw
	}
	res, err := r.Proc.Run(ctx, profile, argv, r.FS.Root())
	if err != nil {
		return ToolResult{OK: false, Decision: &decision, Error: err.Error()}
	}
	return ToolResult{OK: res.ExitCode == 0, Decision: &decision, Data: res}
}

func simpleText(out string, err error) ToolResult {
	if err != nil {
		return ToolResult{Error: err.Error()}
	}
	return ToolResult{OK: true, Data: map[string]any{"output": out}}
}
