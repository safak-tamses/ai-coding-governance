package aigwaudit

import (
	"path/filepath"
	"testing"
	"time"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

// Simulates a crash: the Store is abandoned without a clean Close, then a new
// Store is opened on the same append-only file and continues — events survive
// (master plan §22 "Daemon crash recovery").
func TestAuditCrashRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	s1, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s1.Append(aigwcore.AuditEvent{Operation: "a", Timestamp: time.Now()}); err != nil {
		t.Fatal(err)
	}
	// "crash" — do not Close s1; just open a fresh Store on the same file.
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if err := s2.Append(aigwcore.AuditEvent{Operation: "b", Timestamp: time.Now()}); err != nil {
		t.Fatal(err)
	}
	events, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 recovered events, got %d", len(events))
	}
}
