package aigwcore

import (
	"encoding/json"
	"testing"
)

// Guards against accidental churn in the canonical operation names that the
// whole platform keys on.
func TestCanonicalOperationValues(t *testing.T) {
	if OpWorkspaceApplyPatch != "workspace.apply_patch" {
		t.Fatalf("apply_patch operation name drifted: %q", OpWorkspaceApplyPatch)
	}
	if OpProcessRunProfile != "process.run_profile" {
		t.Fatalf("run_profile operation name drifted: %q", OpProcessRunProfile)
	}
}

// A DENY decision for the plan's canonical example (§18.2) round-trips to JSON
// with the expected field names.
func TestDecisionResponseJSON(t *testing.T) {
	d := DecisionResponse{
		RequestID:     "req-123",
		Decision:      DecisionDeny,
		PolicyID:      "spring-boot-quality",
		PolicyVersion: "1.4.2",
		RuleID:        "no-field-injection",
		Severity:      SeverityCritical,
		Reason:        "Field injection is prohibited.",
		Feedback:      "Use constructor injection.",
		Obligations:   []Obligation{},
		AuditRequired: true,
	}
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got["decision"] != "DENY" {
		t.Fatalf("expected decision DENY, got %v", got["decision"])
	}
	if got["audit_required"] != true {
		t.Fatalf("expected audit_required true, got %v", got["audit_required"])
	}
}
