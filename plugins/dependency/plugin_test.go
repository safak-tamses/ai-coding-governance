package dependency

import (
	"context"
	"testing"

	aigwvalidation "github.com/ai-coding-governance/aigw/crates/aigw-validation"
)

const samplePOM = `<project>
  <dependencies>
    <dependency><groupId>org.springframework.boot</groupId><artifactId>spring-boot-starter-web</artifactId><version>3.2.0</version></dependency>
    <dependency><groupId>com.evil</groupId><artifactId>backdoor</artifactId><version>6.6.6</version></dependency>
  </dependencies>
</project>`

func TestParsePOM(t *testing.T) {
	deps, err := ParsePOM([]byte(samplePOM))
	if err != nil {
		t.Fatal(err)
	}
	if len(deps) != 2 || deps[0].GA() != "org.springframework.boot:spring-boot-starter-web" {
		t.Fatalf("unexpected deps: %+v", deps)
	}
}

func TestAllowlistBlocksUnapproved(t *testing.T) {
	res, _ := Plugin{}.Validate(context.Background(), aigwvalidation.ValidationContext{
		Content: []byte(samplePOM), RuleID: "approved-dependencies",
		Params: map[string]any{"allowlist": []string{"org.springframework.boot:spring-boot-starter-web"}},
	})
	if res.Passed {
		t.Fatal("unapproved dependency must fail")
	}
	if len(res.Findings) != 1 || res.Findings[0].Message == "" {
		t.Fatalf("expected 1 finding for com.evil:backdoor, got %+v", res.Findings)
	}
}
