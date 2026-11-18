// Package semgrep is the Semgrep security/static-analysis connector (master plan
// §10.4, §14.1). It runs the semgrep CLI with --json and maps results to
// findings; if semgrep is unavailable it fails closed (§12.4).
package semgrep

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
	aigwvalidation "github.com/ai-coding-governance/aigw/crates/aigw-validation"
)

const ID = "semgrep"

type sgResult struct {
	CheckID string `json:"check_id"`
	Path    string `json:"path"`
	Start   struct {
		Line int `json:"line"`
	} `json:"start"`
	Extra struct {
		Message  string `json:"message"`
		Severity string `json:"severity"`
	} `json:"extra"`
}

type sgOutput struct {
	Results []sgResult `json:"results"`
}

// ParseResults converts semgrep --json output into findings.
func ParseResults(data []byte) ([]aigwvalidation.Finding, error) {
	var o sgOutput
	if err := json.Unmarshal(data, &o); err != nil {
		return nil, err
	}
	out := make([]aigwvalidation.Finding, 0, len(o.Results))
	for _, r := range o.Results {
		sev := aigwcore.SeverityMedium
		switch r.Extra.Severity {
		case "ERROR":
			sev = aigwcore.SeverityHigh
		case "WARNING":
			sev = aigwcore.SeverityMedium
		case "INFO":
			sev = aigwcore.SeverityLow
		}
		out = append(out, aigwvalidation.Finding{
			Severity: sev, Message: r.Extra.Message, File: r.Path,
			Line: r.Start.Line, Evidence: r.CheckID,
		})
	}
	return out, nil
}

// Run executes semgrep against a path and returns raw JSON.
func Run(ctx context.Context, config, path string) ([]byte, error) {
	bin, err := exec.LookPath("semgrep")
	if err != nil {
		return nil, err
	}
	if config == "" {
		config = "auto"
	}
	cmd := exec.CommandContext(ctx, bin, "--json", "--quiet", "--config", config, path)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	// semgrep exits non-zero when findings exist; that's not an error for us.
	_ = cmd.Run()
	if out.Len() == 0 {
		return nil, errFromStderr(errb.String())
	}
	return out.Bytes(), nil
}

// Plugin implements aigwvalidation.Validator for the "semgrep" type.
type Plugin struct{}

func (Plugin) ID() string      { return "semgrep.scan" }
func (Plugin) Version() string { return "0.1.0" }

func (Plugin) Validate(ctx context.Context, vc aigwvalidation.ValidationContext) (aigwvalidation.ValidationResult, error) {
	path, _ := vc.Params["path"].(string)
	if path == "" {
		// Write content to a temp file to scan.
		f, err := os.CreateTemp("", "aigw-semgrep-*")
		if err != nil {
			return failClosed(vc, "cannot stage content: "+err.Error()), nil
		}
		defer os.Remove(f.Name())
		_, _ = f.Write(vc.Content)
		_ = f.Close()
		path = f.Name()
	}
	config, _ := vc.Params["config"].(string)
	data, err := Run(ctx, config, path)
	if err != nil {
		return failClosed(vc, "semgrep unavailable: "+err.Error()), nil
	}
	findings, err := ParseResults(data)
	if err != nil {
		return failClosed(vc, "invalid semgrep output"), nil
	}
	for i := range findings {
		findings[i].RuleID = vc.RuleID
	}
	return aigwvalidation.ValidationResult{Passed: len(findings) == 0, Findings: findings}, nil
}

func failClosed(vc aigwvalidation.ValidationContext, msg string) aigwvalidation.ValidationResult {
	return aigwvalidation.ValidationResult{Passed: false, Findings: []aigwvalidation.Finding{{
		RuleID: vc.RuleID, Severity: aigwcore.SeverityHigh, Message: msg,
	}}}
}

type stderrError string

func (e stderrError) Error() string { return string(e) }
func errFromStderr(s string) error {
	if s == "" {
		s = "semgrep produced no output"
	}
	return stderrError(s)
}

var _ aigwvalidation.Validator = Plugin{}
