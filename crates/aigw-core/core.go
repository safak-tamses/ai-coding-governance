// Package aigwcore defines the canonical, agent-independent vocabulary shared
// by every component of the AI Coding Governance Platform: operations,
// decisions, enforcement levels/modes, the canonical request/response and the
// canonical audit event.
//
// Keeping this vocabulary in one place is what lets a single policy produce the
// same decision across different agent runtimes (master plan §3, §5, §18).
package aigwcore

import (
	"errors"
	"time"
)

// ErrNotImplemented is returned by scaffold entry points so callers fail loud
// rather than silently succeeding during scaffold stage.
var ErrNotImplemented = errors.New("not implemented (scaffold stage)")

// CanonicalOperation is the provider-independent name of a tool operation.
// Native agent tools (Write, Edit, Bash, …) are mapped onto these by adapters
// (master plan §5.1).
type CanonicalOperation string

const (
	OpWorkspaceListFiles  CanonicalOperation = "workspace.list_files"
	OpWorkspaceReadFile   CanonicalOperation = "workspace.read_file"
	OpWorkspaceSearch     CanonicalOperation = "workspace.search"
	OpWorkspaceCreateFile CanonicalOperation = "workspace.create_file"
	OpWorkspaceApplyPatch CanonicalOperation = "workspace.apply_patch"
	OpWorkspaceDeleteFile CanonicalOperation = "workspace.delete_file"
	OpWorkspaceMoveFile   CanonicalOperation = "workspace.move_file"

	OpProcessListProfiles CanonicalOperation = "process.list_profiles"
	OpProcessRunProfile   CanonicalOperation = "process.run_profile"
	OpProcessGetResult    CanonicalOperation = "process.get_result"
	OpProcessCancel       CanonicalOperation = "process.cancel"

	OpGitStatus       CanonicalOperation = "git.status"
	OpGitDiff         CanonicalOperation = "git.diff"
	OpGitBranchCreate CanonicalOperation = "git.branch_create"
	OpGitCommit       CanonicalOperation = "git.commit"
	OpGitPush         CanonicalOperation = "git.push"

	OpQualityEvaluate      CanonicalOperation = "quality.evaluate"
	OpQualityGetReport     CanonicalOperation = "quality.get_report"
	OpSecurityScan         CanonicalOperation = "security.scan"
	OpDependencyValidate   CanonicalOperation = "dependency.validate"
	OpArchitectureValidate CanonicalOperation = "architecture.validate"

	OpPolicyExplain           CanonicalOperation = "policy.explain"
	OpPolicyGetEffectiveRules CanonicalOperation = "policy.get_effective_rules"
	OpApprovalRequest         CanonicalOperation = "approval.request"
)

// Trigger is a canonical policy trigger category (master plan §9.3).
type Trigger string

const (
	TriggerPromptSubmission     Trigger = "prompt_submission"
	TriggerBeforeToolExecution  Trigger = "before_tool_execution"
	TriggerAfterToolExecution   Trigger = "after_tool_execution"
	TriggerAfterToolBatch       Trigger = "after_tool_batch"
	TriggerBeforeTaskCompletion Trigger = "before_task_completion"
	TriggerRepositoryEvent      Trigger = "repository_event"
	TriggerPullRequestEvent     Trigger = "pull_request_event"
	TriggerCIValidation         Trigger = "ci_validation"
	TriggerScheduledScan        Trigger = "scheduled_scan"
)

// Decision is the policy decision outcome (master plan §9.4).
// Do not confuse DecisionDeny (an outcome) with EnforcementModeBlock (a mode).
type Decision string

const (
	DecisionAllow            Decision = "ALLOW"
	DecisionDeny             Decision = "DENY"
	DecisionApprovalRequired Decision = "APPROVAL_REQUIRED"
	DecisionTransform        Decision = "TRANSFORM"
)

// EnforcementMode is how a policy enforces its decisions (master plan §9.4).
type EnforcementMode string

const (
	EnforcementModeObserve   EnforcementMode = "OBSERVE"
	EnforcementModeWarn      EnforcementMode = "WARN"
	EnforcementModeBlock     EnforcementMode = "BLOCK"
	EnforcementModeApproval  EnforcementMode = "APPROVAL"
	EnforcementModeRemediate EnforcementMode = "REMEDIATE"
)

// EnforcementLevel is the real-world guarantee an integration provides
// (master plan §5.4). "Integration available" != "all operations enforced".
type EnforcementLevel string

const (
	EnforcementLevelE0 EnforcementLevel = "E0" // Observe
	EnforcementLevelE1 EnforcementLevel = "E1" // Advisory
	EnforcementLevelE2 EnforcementLevel = "E2" // Native enforcement
	EnforcementLevelE3 EnforcementLevel = "E3" // Runtime enforcement + OS sandbox
	EnforcementLevelE4 EnforcementLevel = "E4" // Enterprise (E3 + MDM/endpoint/network/CI)
)

// Severity classifies a rule/finding.
type Severity string

const (
	SeverityLow      Severity = "LOW"
	SeverityMedium   Severity = "MEDIUM"
	SeverityHigh     Severity = "HIGH"
	SeverityCritical Severity = "CRITICAL"
)

// CanonicalRequest is the normalized tool request evaluated by the policy
// runtime (master plan §18.4). Identity and workspace fields MUST be resolved
// from trusted sources, never trusted from the agent directly (§15.3, §18.4).
type CanonicalRequest struct {
	RequestID            string             `json:"request_id"`
	TraceID              string             `json:"trace_id"`
	OrganizationID       string             `json:"organization_id"`
	DeviceID             string             `json:"device_id"`
	AuthenticatedSubject string             `json:"authenticated_subject"`
	Provider             string             `json:"provider"`
	AgentVersion         string             `json:"agent_version"`
	SessionID            string             `json:"session_id"`
	WorkspaceID          string             `json:"workspace_id"`
	RepositoryID         string             `json:"repository_id"`
	Operation            CanonicalOperation `json:"operation"`
	Resource             string             `json:"resource"`
	PolicyVersion        string             `json:"policy_version"`
	Arguments            map[string]any     `json:"arguments"`
}

// ObligationType enumerates post-decision obligations (master plan §18.3).
type ObligationType string

const (
	ObligationPostExecutionValidation ObligationType = "POST_EXECUTION_VALIDATION"
	ObligationAudit                   ObligationType = "AUDIT"
)

// Obligation is an additional control attached to a decision.
type Obligation struct {
	Type      ObligationType `json:"type"`
	Validator string         `json:"validator,omitempty"`
	Level     string         `json:"level,omitempty"`
}

// DecisionResponse is the canonical decision returned to the agent
// (master plan §18.2 / §18.3).
type DecisionResponse struct {
	RequestID     string       `json:"request_id"`
	Decision      Decision     `json:"decision"`
	PolicyID      string       `json:"policy_id,omitempty"`
	PolicyVersion string       `json:"policy_version,omitempty"`
	RuleID        string       `json:"rule_id,omitempty"`
	Severity      Severity     `json:"severity,omitempty"`
	Reason        string       `json:"reason,omitempty"`
	Feedback      string       `json:"feedback,omitempty"`
	Obligations   []Obligation `json:"obligations"`
	AuditRequired bool         `json:"audit_required"`
}

// AuditEvent is the canonical audit record (master plan §13.1).
// Model/provider fields that cannot be reliably obtained MUST be marked
// "unknown"/"unverified"; agent-supplied identity is never trusted (§13.1).
type AuditEvent struct {
	EventID        string             `json:"event_id"`
	TraceID        string             `json:"trace_id"`
	OrganizationID string             `json:"organization_id"`
	UserID         string             `json:"user_id"`
	DeviceID       string             `json:"device_id"`
	Provider       string             `json:"provider"`
	AgentVersion   string             `json:"agent_version"`
	ModelProvider  string             `json:"model_provider"`
	ModelID        string             `json:"model_id"`
	SessionID      string             `json:"session_id"`
	RepositoryID   string             `json:"repository_id"`
	Operation      CanonicalOperation `json:"operation"`
	Resource       string             `json:"resource"`
	PolicyID       string             `json:"policy_id"`
	PolicyVersion  string             `json:"policy_version"`
	RuleID         string             `json:"rule_id"`
	Decision       Decision           `json:"decision"`
	Severity       Severity           `json:"severity"`
	DurationMS     int64              `json:"duration_ms"`
	Timestamp      time.Time          `json:"timestamp"`
}
