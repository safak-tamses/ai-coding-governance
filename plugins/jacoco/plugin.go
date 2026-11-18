// Package jacoco is the JaCoCo coverage validator (master plan §10.4, §14.1).
// It parses a JaCoCo XML report and fails when line coverage is below the
// policy's minimum_coverage threshold. Real encoding/xml parsing, no network.
package jacoco

import (
	"context"
	"encoding/xml"
	"fmt"
	"os"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
	aigwvalidation "github.com/ai-coding-governance/aigw/crates/aigw-validation"
)

const ID = "jacoco"

type counter struct {
	Type    string `xml:"type,attr"`
	Missed  int    `xml:"missed,attr"`
	Covered int    `xml:"covered,attr"`
}

type report struct {
	XMLName  xml.Name  `xml:"report"`
	Counters []counter `xml:"counter"`
}

// LineCoverage parses a JaCoCo XML report and returns line coverage percent.
func LineCoverage(data []byte) (float64, error) {
	var r report
	if err := xml.Unmarshal(data, &r); err != nil {
		return 0, err
	}
	for _, c := range r.Counters {
		if c.Type == "LINE" {
			total := c.Missed + c.Covered
			if total == 0 {
				return 100, nil
			}
			return float64(c.Covered) / float64(total) * 100, nil
		}
	}
	return 0, fmt.Errorf("no LINE counter in report")
}

// Plugin implements aigwvalidation.Validator for the "jacoco" validator type.
type Plugin struct{}

func (Plugin) ID() string      { return "jacoco.coverage" }
func (Plugin) Version() string { return "0.1.0" }

func (Plugin) Validate(_ context.Context, vc aigwvalidation.ValidationContext) (aigwvalidation.ValidationResult, error) {
	minCov := 80.0
	if v, ok := vc.Params["minimum_coverage"]; ok {
		switch n := v.(type) {
		case float64:
			minCov = n
		case int:
			minCov = float64(n)
		}
	}
	data := vc.Content
	if p, ok := vc.Params["report_path"].(string); ok && p != "" {
		b, err := os.ReadFile(p)
		if err != nil {
			return aigwvalidation.ValidationResult{Passed: false, Findings: []aigwvalidation.Finding{{
				RuleID: vc.RuleID, Severity: aigwcore.SeverityHigh,
				Message: "jacoco report not found: " + err.Error(),
			}}}, nil
		}
		data = b
	}
	if len(data) == 0 {
		// No report => cannot assert coverage => fail-closed (§12.4).
		return aigwvalidation.ValidationResult{Passed: false, Findings: []aigwvalidation.Finding{{
			RuleID: vc.RuleID, Severity: aigwcore.SeverityHigh, Message: "no coverage report available (fail-closed)",
		}}}, nil
	}
	cov, err := LineCoverage(data)
	if err != nil {
		return aigwvalidation.ValidationResult{Passed: false, Findings: []aigwvalidation.Finding{{
			RuleID: vc.RuleID, Severity: aigwcore.SeverityHigh, Message: "invalid jacoco report: " + err.Error(),
		}}}, nil
	}
	if cov < minCov {
		return aigwvalidation.ValidationResult{Passed: false, Findings: []aigwvalidation.Finding{{
			RuleID: vc.RuleID, Severity: aigwcore.SeverityHigh,
			Message: fmt.Sprintf("line coverage %.1f%% is below required %.1f%%", cov, minCov),
		}}}, nil
	}
	return aigwvalidation.ValidationResult{Passed: true}, nil
}

var _ aigwvalidation.Validator = Plugin{}
