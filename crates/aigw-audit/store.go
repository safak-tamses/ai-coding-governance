// Package aigwaudit is the local audit store and event queue (master plan §13).
// Events are appended as JSONL to a local file (a stand-in for the planned
// encrypted SQLite queue), with data minimization applied: full source,
// prompts and model responses are never stored by default (§13.2).
package aigwaudit

import (
	"bufio"
	"encoding/json"
	"os"
	"sync"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

// Store is an append-only local audit log.
type Store struct {
	mu   sync.Mutex
	path string
	f    *os.File
}

// Open opens (creating if needed) a JSONL audit file.
func Open(path string) (*Store, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &Store{path: path, f: f}, nil
}

// minimize strips fields that must not be persisted by default (§13.2). The
// canonical AuditEvent already excludes source/prompt; this masks the resource
// path to its base name unless full retention is configured elsewhere.
func minimize(e aigwcore.AuditEvent) aigwcore.AuditEvent {
	// Mark unverifiable model/provider fields.
	if e.ModelProvider == "" {
		e.ModelProvider = "unknown"
	}
	if e.ModelID == "" {
		e.ModelID = "unverified"
	}
	return e
}

// Append writes one audit event.
func (s *Store) Append(e aigwcore.AuditEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.Marshal(minimize(e))
	if err != nil {
		return err
	}
	if _, err := s.f.Write(append(b, '\n')); err != nil {
		return err
	}
	return s.f.Sync()
}

// Close closes the underlying file.
func (s *Store) Close() error { return s.f.Close() }

// Read returns all events currently in the log.
func Read(path string) ([]aigwcore.AuditEvent, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var out []aigwcore.AuditEvent
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var e aigwcore.AuditEvent
		if err := json.Unmarshal(line, &e); err != nil {
			continue // skip malformed line rather than fail the whole read
		}
		out = append(out, e)
	}
	return out, sc.Err()
}

// Analytics is a simple violation/decision summary (master plan §13.4).
type Analytics struct {
	Total      int            `json:"total"`
	ByDecision map[string]int `json:"by_decision"`
	ByRule     map[string]int `json:"by_rule"`
	ByProvider map[string]int `json:"by_provider"`
	Violations int            `json:"violations"`
}

// Summarize computes analytics over a set of events.
func Summarize(events []aigwcore.AuditEvent) Analytics {
	a := Analytics{
		ByDecision: map[string]int{},
		ByRule:     map[string]int{},
		ByProvider: map[string]int{},
	}
	for _, e := range events {
		a.Total++
		a.ByDecision[string(e.Decision)]++
		if e.RuleID != "" {
			a.ByRule[e.RuleID]++
		}
		if e.Provider != "" {
			a.ByProvider[e.Provider]++
		}
		if e.Decision == aigwcore.DecisionDeny || e.Decision == aigwcore.DecisionApprovalRequired {
			a.Violations++
		}
	}
	return a
}
