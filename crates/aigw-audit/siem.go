package aigwaudit

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

// SIEM export and retention (master plan §13.2, §9 acceptance). Audit events can
// be exported in CEF (the common SIEM format) for ingestion by Splunk/QRadar/
// etc., and old events pruned per the retention policy.

func cefSeverity(s aigwcore.Severity) int {
	switch s {
	case aigwcore.SeverityCritical:
		return 10
	case aigwcore.SeverityHigh:
		return 8
	case aigwcore.SeverityMedium:
		return 5
	default:
		return 2
	}
}

func cefEscape(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "|", "\\|")
	return s
}

// ExportCEF writes events to w in ArcSight CEF (one line per event).
func ExportCEF(events []aigwcore.AuditEvent, w io.Writer) error {
	for _, e := range events {
		header := fmt.Sprintf("CEF:0|AIGW|governance-gateway|0.1.0|%s|%s|%d|",
			cefEscape(e.RuleID), cefEscape(string(e.Operation)), cefSeverity(e.Severity))
		ext := fmt.Sprintf("rt=%d suser=%s deviceExternalId=%s cs1Label=policy cs1=%s cs2Label=decision cs2=%s fname=%s",
			e.Timestamp.UnixMilli(), e.UserID, e.DeviceID, e.PolicyID, e.Decision, cefEscape(e.Resource))
		if _, err := fmt.Fprintln(w, header+ext); err != nil {
			return err
		}
	}
	return nil
}

// Prune rewrites the JSONL audit file, dropping events older than olderThan.
// Returns the number of events kept. This implements retention enforcement.
func Prune(path string, olderThan time.Time) (int, error) {
	events, err := Read(path)
	if err != nil {
		return 0, err
	}
	var kept []aigwcore.AuditEvent
	for _, e := range events {
		if e.Timestamp.After(olderThan) {
			kept = append(kept, e)
		}
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	st := &Store{path: path, f: f}
	for _, e := range kept {
		if err := st.Append(e); err != nil {
			f.Close()
			return 0, err
		}
	}
	if err := f.Close(); err != nil {
		return 0, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return 0, err
	}
	return len(kept), nil
}
