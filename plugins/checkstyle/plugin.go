// Package checkstyle is the Checkstyle connector/validator (master plan §10.4,
// §14.1). It parses a Checkstyle XML result and fails when any error-severity
// violation is present. Real encoding/xml parsing, no network.
package checkstyle

import (
	"context"
	"encoding/xml"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
	aigwvalidation "github.com/ai-coding-governance/aigw/crates/aigw-validation"
)

const ID = "checkstyle"

type csError struct {
	Line     int    `xml:"line,attr"`
	Column   int    `xml:"column,attr"`
	Severity string `xml:"severity,attr"`
	Message  string `xml:"message,attr"`
	Source   string `xml:"source,attr"`
}

type csFile struct {
	Name   string    `xml:"name,attr"`
	Errors []csError `xml:"error"`
}

type csReport struct {
	XMLName xml.Name `xml:"checkstyle"`
	Files   []csFile `xml:"file"`
}

// Parse returns all Checkstyle violations from an XML report.
func Parse(data []byte) ([]aigwvalidation.Finding, error) {
	var r csReport
	if err := xml.Unmarshal(data, &r); err != nil {
		return nil, err
	}
	var out []aigwvalidation.Finding
	for _, f := range r.Files {
		for _, e := range f.Errors {
			out = append(out, aigwvalidation.Finding{
				Severity: mapSeverity(e.Severity),
				Message:  e.Message,
				File:     f.Name,
				Line:     e.Line,
				Evidence: e.Source,
			})
		}
	}
	return out, nil
}

func mapSeverity(s string) aigwcore.Severity {
	switch s {
	case "error":
		return aigwcore.SeverityHigh
	case "warning":
		return aigwcore.SeverityMedium
	default:
		return aigwcore.SeverityLow
	}
}

// Plugin implements aigwvalidation.Validator for the "checkstyle" type.
type Plugin struct{}

func (Plugin) ID() string      { return "checkstyle.lint" }
func (Plugin) Version() string { return "0.1.0" }

func (Plugin) Validate(_ context.Context, vc aigwvalidation.ValidationContext) (aigwvalidation.ValidationResult, error) {
	findings, err := Parse(vc.Content)
	if err != nil {
		return aigwvalidation.ValidationResult{Passed: false, Findings: []aigwvalidation.Finding{{
			RuleID: vc.RuleID, Severity: aigwcore.SeverityMedium, Message: "invalid checkstyle report: " + err.Error(),
		}}}, nil
	}
	for i := range findings {
		findings[i].RuleID = vc.RuleID
	}
	hasError := false
	for _, f := range findings {
		if f.Severity == aigwcore.SeverityHigh {
			hasError = true
		}
	}
	return aigwvalidation.ValidationResult{Passed: !hasError, Findings: findings}, nil
}

var _ aigwvalidation.Validator = Plugin{}
