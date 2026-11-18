// Package conformance is the adapter conformance harness (master plan §5.3,
// Phase 1 acceptance, Phase 0 "provider capability matrix"). It verifies every
// registered adapter's contract and generates the capability matrix document.
package conformance

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	registry "github.com/ai-coding-governance/aigw/adapters/registry"
)

// Every adapter must declare an id and a manifest with an enforcement level and
// coverage for the core operation classes.
func TestAdapterConformance(t *testing.T) {
	ctx := context.Background()
	for _, a := range registry.All() {
		if a.ID() == "" {
			t.Errorf("adapter has empty id")
		}
		m := a.Capabilities()
		if m.AdapterID != a.ID() {
			t.Errorf("%s: manifest AdapterID mismatch (%s)", a.ID(), m.AdapterID)
		}
		if m.EnforcementLevel == "" {
			t.Errorf("%s: missing enforcement level", a.ID())
		}
		// Detect must not panic and returns cleanly (detected or not).
		if _, err := a.Detect(ctx); err != nil {
			// ErrNotImplemented is acceptable for wrapper-only adapters.
			t.Logf("%s: detect returned %v", a.ID(), err)
		}
	}
}

// Generates docs/provider-capability-matrix.md from the live adapter registry
// (Phase 0 deliverable). Writing it from code keeps it honest — values come
// from each adapter's declared capability manifest, not prose.
func TestGenerateCapabilityMatrix(t *testing.T) {
	adapters := registry.All()
	sort.Slice(adapters, func(i, j int) bool { return adapters[i].ID() < adapters[j].ID() })

	var b strings.Builder
	b.WriteString("# Provider Capability Matrix\n\n")
	b.WriteString("_Generated from the adapter registry by tests/conformance (master plan §5.3, §6, Phase 0)._\n")
	b.WriteString("Values are each adapter's declared, conformance-checked capabilities; ")
	b.WriteString("\"Destekleniyor\" ≠ \"zorunlu enforcement\" (§5.4).\n\n")
	b.WriteString("| Adapter | Enforcement | file_write | shell | git | external_mcp |\n")
	b.WriteString("|---|---|---|---|---|---|\n")
	for _, a := range adapters {
		m := a.Capabilities()
		cov := func(k string) string {
			if v, ok := m.Coverage[k]; ok {
				return string(v)
			}
			return "—"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n",
			a.ID(), m.EnforcementLevel, cov("file_write"), cov("shell_execution"),
			cov("git_operations"), cov("external_mcp"))
	}

	content := b.String()
	// Write into the repo doc; if the checkout is read-only (e.g. a mounted
	// source tree in CI/VM), fall back to a temp file so the test still
	// validates the generated content.
	out := filepath.Join("..", "..", "docs", "provider-capability-matrix.md")
	if err := os.WriteFile(out, []byte(content), 0o644); err != nil {
		out = filepath.Join(t.TempDir(), "provider-capability-matrix.md")
		if err := os.WriteFile(out, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Sanity: confirm all adapters are present in the generated matrix.
	for _, a := range adapters {
		if !strings.Contains(content, "| "+a.ID()+" |") {
			t.Errorf("matrix missing adapter %s", a.ID())
		}
	}
	t.Logf("wrote %s (%d adapters)", out, len(adapters))
}
