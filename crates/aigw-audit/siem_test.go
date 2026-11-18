package aigwaudit

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

func TestExportCEF(t *testing.T) {
	events := []aigwcore.AuditEvent{{
		RuleID: "no-field-injection", Operation: aigwcore.OpWorkspaceApplyPatch,
		Severity: aigwcore.SeverityCritical, Decision: aigwcore.DecisionDeny,
		UserID: "alice", DeviceID: "d1", PolicyID: "sb", Resource: "src/P.java",
		Timestamp: time.Now(),
	}}
	var buf bytes.Buffer
	if err := ExportCEF(events, &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.HasPrefix(out, "CEF:0|AIGW|governance-gateway|") {
		t.Fatalf("not CEF: %s", out)
	}
	if !strings.Contains(out, "cs2=DENY") || !strings.Contains(out, "no-field-injection") {
		t.Fatalf("CEF missing fields: %s", out)
	}
}

func TestRetentionPrune(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	st, _ := Open(path)
	old := aigwcore.AuditEvent{Operation: "x", Timestamp: time.Now().Add(-48 * time.Hour)}
	recent := aigwcore.AuditEvent{Operation: "y", Timestamp: time.Now()}
	_ = st.Append(old)
	_ = st.Append(recent)
	st.Close()

	kept, err := Prune(path, time.Now().Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if kept != 1 {
		t.Fatalf("expected 1 kept, got %d", kept)
	}
	events, _ := Read(path)
	if len(events) != 1 || events[0].Operation != "y" {
		t.Fatalf("retention kept wrong event: %+v", events)
	}
}
