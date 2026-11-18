// Package dependency is the dependency governance validator (master plan §14.4).
// It parses a Maven pom.xml and fails when a dependency coordinate
// (group:artifact) is not on the policy allowlist. Real encoding/xml parsing.
package dependency

import (
	"context"
	"encoding/xml"
	"strings"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
	aigwvalidation "github.com/ai-coding-governance/aigw/crates/aigw-validation"
)

const ID = "dependency"

type pomDep struct {
	GroupID    string `xml:"groupId"`
	ArtifactID string `xml:"artifactId"`
	Version    string `xml:"version"`
}

type pom struct {
	XMLName      xml.Name `xml:"project"`
	Dependencies []pomDep `xml:"dependencies>dependency"`
}

// Coordinate is a parsed Maven dependency.
type Coordinate struct {
	Group    string
	Artifact string
	Version  string
}

func (c Coordinate) GA() string { return c.Group + ":" + c.Artifact }

// ParsePOM extracts dependency coordinates from a pom.xml.
func ParsePOM(data []byte) ([]Coordinate, error) {
	var p pom
	if err := xml.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	out := make([]Coordinate, 0, len(p.Dependencies))
	for _, d := range p.Dependencies {
		out = append(out, Coordinate{
			Group:    strings.TrimSpace(d.GroupID),
			Artifact: strings.TrimSpace(d.ArtifactID),
			Version:  strings.TrimSpace(d.Version),
		})
	}
	return out, nil
}

// Plugin implements aigwvalidation.Validator for the "dependency" type.
type Plugin struct{}

func (Plugin) ID() string      { return "dependency.allowlist" }
func (Plugin) Version() string { return "0.1.0" }

func (Plugin) Validate(_ context.Context, vc aigwvalidation.ValidationContext) (aigwvalidation.ValidationResult, error) {
	allow := map[string]bool{}
	switch raw := vc.Params["allowlist"].(type) {
	case []string:
		for _, a := range raw {
			allow[a] = true
		}
	case []any:
		for _, a := range raw {
			if s, ok := a.(string); ok {
				allow[s] = true
			}
		}
	}
	if len(allow) == 0 {
		return aigwvalidation.ValidationResult{Passed: false, Findings: []aigwvalidation.Finding{{
			RuleID: vc.RuleID, Severity: aigwcore.SeverityHigh, Message: "dependency allowlist not configured (fail-closed)",
		}}}, nil
	}
	deps, err := ParsePOM(vc.Content)
	if err != nil {
		// Not a pom.xml (e.g. a Java source edit): nothing to govern here.
		return aigwvalidation.ValidationResult{Passed: true}, nil
	}
	var findings []aigwvalidation.Finding
	for _, d := range deps {
		if !allow[d.GA()] {
			findings = append(findings, aigwvalidation.Finding{
				RuleID: vc.RuleID, Severity: aigwcore.SeverityHigh,
				Message: "dependency not approved by policy: " + d.GA(), Evidence: d.Version,
			})
		}
	}
	return aigwvalidation.ValidationResult{Passed: len(findings) == 0, Findings: findings}, nil
}

var _ aigwvalidation.Validator = Plugin{}
