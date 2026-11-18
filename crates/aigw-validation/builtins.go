package aigwvalidation

import (
	"context"
	"regexp"
	"strings"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

// RegisterBuiltins registers the in-process reference validators used by the
// MVP. Returns the runtime for chaining.
func RegisterBuiltins(r *Runtime) *Runtime {
	r.Register("ast", JavaFieldInjection{})
	r.Register("security", SecretScan{})
	r.Register("dependency_registry", DependencyAllowlist{})
	return r
}

// ---------------------------------------------------------------------------
// JavaFieldInjection implements the `no-field-injection` rule (master plan
// §9.1/§9.5): Spring field injection via @Autowired/@Inject/@Resource on a
// field is prohibited; constructor injection must be used instead.
//
// This is a pragmatic line-oriented detector, not a full Java parser: it flags
// an injection annotation that is directly followed (ignoring other
// annotations/comments/blank lines) by a field declaration rather than a
// constructor or method.
type JavaFieldInjection struct{}

func (JavaFieldInjection) ID() string      { return "java.no-field-injection" }
func (JavaFieldInjection) Version() string { return "0.1.0" }

var (
	injectionAnno = regexp.MustCompile(`^\s*@(Autowired|Inject|Resource)\b`)
	otherAnno     = regexp.MustCompile(`^\s*@\w+`)
	// A field declaration: [modifiers] Type name ... ;  (no '(' => not a method/ctor)
	fieldDecl    = regexp.MustCompile(`^\s*(public|private|protected|static|final|transient|volatile|\s)*[A-Za-z_][\w.<>,\[\] ]*\s+[A-Za-z_]\w*\s*(=|;)`)
	methodOrCtor = regexp.MustCompile(`\(`)
)

func (j JavaFieldInjection) Validate(_ context.Context, vc ValidationContext) (ValidationResult, error) {
	lines := strings.Split(string(vc.Content), "\n")
	var findings []Finding
	for i := 0; i < len(lines); i++ {
		if !injectionAnno.MatchString(lines[i]) {
			continue
		}
		// Look ahead to the next meaningful (non-blank, non-comment, non-anno) line.
		j := i + 1
		for j < len(lines) {
			t := strings.TrimSpace(lines[j])
			if t == "" || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "*") || strings.HasPrefix(t, "/*") {
				j++
				continue
			}
			if otherAnno.MatchString(lines[j]) {
				j++
				continue
			}
			break
		}
		if j >= len(lines) {
			continue
		}
		target := lines[j]
		if methodOrCtor.MatchString(target) {
			continue // constructor/method/setter injection is allowed
		}
		if fieldDecl.MatchString(target) {
			findings = append(findings, Finding{
				RuleID:   vc.RuleID,
				Severity: aigwcore.SeverityCritical,
				Message:  "Field injection detected; use constructor injection.",
				File:     vc.Resource,
				Line:     i + 1,
				Evidence: strings.TrimSpace(lines[i]) + " -> " + strings.TrimSpace(target),
			})
		}
	}
	return ValidationResult{Passed: len(findings) == 0, Findings: findings}, nil
}

// ---------------------------------------------------------------------------
// SecretScan implements the `no-hardcoded-secrets` baseline rule (§15.1 #10).
type SecretScan struct{}

func (SecretScan) ID() string      { return "security.secret-scan" }
func (SecretScan) Version() string { return "0.1.0" }

var secretPatterns = []struct {
	name string
	re   *regexp.Regexp
}{
	{"aws-access-key-id", regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`)},
	{"github-token", regexp.MustCompile(`\bghp_[0-9A-Za-z]{36}\b`)},
	{"slack-token", regexp.MustCompile(`\bxox[baprs]-[0-9A-Za-z-]{10,}\b`)},
	{"private-key-block", regexp.MustCompile(`-----BEGIN (RSA |EC |OPENSSH |PGP )?PRIVATE KEY-----`)},
	{"generic-secret-assignment", regexp.MustCompile(`(?i)\b(password|passwd|secret|api[_-]?key|token)\b\s*[:=]\s*["'][^"'\s]{8,}["']`)},
}

func (s SecretScan) Validate(_ context.Context, vc ValidationContext) (ValidationResult, error) {
	lines := strings.Split(string(vc.Content), "\n")
	var findings []Finding
	for i, line := range lines {
		for _, p := range secretPatterns {
			if p.re.MatchString(line) {
				findings = append(findings, Finding{
					RuleID:   vc.RuleID,
					Severity: aigwcore.SeverityCritical,
					Message:  "Potential hardcoded secret: " + p.name,
					File:     vc.Resource,
					Line:     i + 1,
					Evidence: p.name,
				})
			}
		}
	}
	return ValidationResult{Passed: len(findings) == 0, Findings: findings}, nil
}

// ---------------------------------------------------------------------------
// DependencyAllowlist implements `approved-dependencies` (§9.5): it fails when
// the changed content introduces a dependency coordinate that is not on the
// allowlist supplied via rule params ("allowlist": []string of "group:artifact").
type DependencyAllowlist struct{}

func (DependencyAllowlist) ID() string      { return "dependency.allowlist" }
func (DependencyAllowlist) Version() string { return "0.1.0" }

// Maven <dependency> coordinate (groupId + artifactId), minimal extraction.
var mvnGroup = regexp.MustCompile(`<groupId>([^<]+)</groupId>`)
var mvnArtifact = regexp.MustCompile(`<artifactId>([^<]+)</artifactId>`)

func (d DependencyAllowlist) Validate(_ context.Context, vc ValidationContext) (ValidationResult, error) {
	allow := map[string]bool{}
	if raw, ok := vc.Params["allowlist"].([]string); ok {
		for _, a := range raw {
			allow[a] = true
		}
	} else if raw, ok := vc.Params["allowlist"].([]any); ok {
		for _, a := range raw {
			if s, ok := a.(string); ok {
				allow[s] = true
			}
		}
	}
	if len(allow) == 0 {
		// No allowlist configured => cannot assert approval => fail-closed.
		return ValidationResult{Passed: false, Findings: []Finding{{
			RuleID: vc.RuleID, Severity: aigwcore.SeverityHigh,
			Message: "dependency allowlist not configured (fail-closed)",
		}}}, nil
	}
	content := string(vc.Content)
	groups := mvnGroup.FindAllStringSubmatch(content, -1)
	arts := mvnArtifact.FindAllStringSubmatch(content, -1)
	var findings []Finding
	n := len(groups)
	if len(arts) < n {
		n = len(arts)
	}
	for i := 0; i < n; i++ {
		coord := strings.TrimSpace(groups[i][1]) + ":" + strings.TrimSpace(arts[i][1])
		if !allow[coord] {
			findings = append(findings, Finding{
				RuleID: vc.RuleID, Severity: aigwcore.SeverityHigh,
				Message: "Dependency not approved by policy: " + coord, File: vc.Resource,
			})
		}
	}
	return ValidationResult{Passed: len(findings) == 0, Findings: findings}, nil
}
