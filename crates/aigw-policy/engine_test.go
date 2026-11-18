package aigwpolicy

import (
	"context"
	"testing"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
	aigwvalidation "github.com/ai-coding-governance/aigw/crates/aigw-validation"
)

func testEngine(t *testing.T) *Engine {
	t.Helper()
	bundle := []byte(`{
      "apiVersion":"aigateway.io/v1","kind":"Policy","scope_level":5,
      "metadata":{"id":"spring-boot-quality","version":"1.0.0","owner":"arch"},
      "spec":{"scope":{"languages":["java"]},"enforcement":"block","rules":[
        {"id":"no-field-injection","trigger":"before_tool_execution","operation":"workspace.apply_patch",
         "severity":"CRITICAL","validator":{"type":"ast","engine":"java","rule":"no-field-injection"},
         "action":{"decision":"DENY","feedback":"Use constructor injection."}}
      ]}}`)
	p, err := LoadPolicy(bundle)
	if err != nil {
		t.Fatal(err)
	}
	vr := aigwvalidation.RegisterBuiltins(aigwvalidation.NewRuntime())
	return NewEngine([]*Policy{p}, vr)
}

func TestEngine_DeniesFieldInjection(t *testing.T) {
	e := testEngine(t)
	req := aigwcore.CanonicalRequest{
		RequestID: "r1",
		Operation: aigwcore.OpWorkspaceApplyPatch,
		Resource:  "src/PaymentService.java",
		Arguments: map[string]any{"content": "public class X {\n  @Autowired\n  private Repo repo;\n}"},
	}
	resp := e.Evaluate(context.Background(), req, aigwcore.TriggerBeforeToolExecution)
	if resp.Decision != aigwcore.DecisionDeny {
		t.Fatalf("expected DENY, got %s", resp.Decision)
	}
	if resp.RuleID != "no-field-injection" || resp.Feedback == "" {
		t.Fatalf("expected rule+feedback, got %+v", resp)
	}
}

func TestEngine_AllowsConstructorInjection(t *testing.T) {
	e := testEngine(t)
	req := aigwcore.CanonicalRequest{
		RequestID: "r2",
		Operation: aigwcore.OpWorkspaceApplyPatch,
		Resource:  "src/PaymentService.java",
		Arguments: map[string]any{"content": "public class X {\n  private final Repo repo;\n  @Autowired\n  public X(Repo r){this.repo=r;}\n}"},
	}
	resp := e.Evaluate(context.Background(), req, aigwcore.TriggerBeforeToolExecution)
	if resp.Decision != aigwcore.DecisionAllow {
		t.Fatalf("expected ALLOW, got %s (%+v)", resp.Decision, resp)
	}
	if !resp.AuditRequired {
		t.Fatal("ALLOW must still require audit")
	}
}

func TestEngine_NonJavaResourceNotMatched(t *testing.T) {
	e := testEngine(t)
	req := aigwcore.CanonicalRequest{
		RequestID: "r3",
		Operation: aigwcore.OpWorkspaceApplyPatch,
		Resource:  "README.md",
		Arguments: map[string]any{"content": "@Autowired private X y;"},
	}
	resp := e.Evaluate(context.Background(), req, aigwcore.TriggerBeforeToolExecution)
	if resp.Decision != aigwcore.DecisionAllow {
		t.Fatalf("java rule must not apply to README.md, got %s", resp.Decision)
	}
}
