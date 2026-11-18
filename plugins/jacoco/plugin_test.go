package jacoco

import (
	"context"
	"testing"

	aigwvalidation "github.com/ai-coding-governance/aigw/crates/aigw-validation"
)

const sampleReport = `<?xml version="1.0"?>
<report name="demo">
  <counter type="INSTRUCTION" missed="20" covered="80"/>
  <counter type="LINE" missed="30" covered="70"/>
</report>`

func TestLineCoverage(t *testing.T) {
	cov, err := LineCoverage([]byte(sampleReport))
	if err != nil {
		t.Fatal(err)
	}
	if cov != 70 {
		t.Fatalf("expected 70%%, got %.1f", cov)
	}
}

func TestValidateBelowThreshold(t *testing.T) {
	res, _ := Plugin{}.Validate(context.Background(), aigwvalidation.ValidationContext{
		Content: []byte(sampleReport), RuleID: "minimum-test-coverage",
		Params: map[string]any{"minimum_coverage": 80},
	})
	if res.Passed {
		t.Fatal("70%% < 80%% must fail")
	}
}

func TestValidateAboveThreshold(t *testing.T) {
	res, _ := Plugin{}.Validate(context.Background(), aigwvalidation.ValidationContext{
		Content: []byte(sampleReport), RuleID: "minimum-test-coverage",
		Params: map[string]any{"minimum_coverage": 60},
	})
	if !res.Passed {
		t.Fatalf("70%% >= 60%% must pass: %+v", res.Findings)
	}
}
