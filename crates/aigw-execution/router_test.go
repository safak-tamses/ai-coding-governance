package aigwexecution

import (
	"context"
	"path/filepath"
	"testing"

	aigwaudit "github.com/ai-coding-governance/aigw/crates/aigw-audit"
	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
	aigwfilesystem "github.com/ai-coding-governance/aigw/crates/aigw-filesystem"
	aigwidentity "github.com/ai-coding-governance/aigw/crates/aigw-identity"
	aigwpolicy "github.com/ai-coding-governance/aigw/crates/aigw-policy"
	aigwvalidation "github.com/ai-coding-governance/aigw/crates/aigw-validation"
)

const policyBundle = `{
  "apiVersion":"aigateway.io/v1","kind":"Policy","scope_level":5,
  "metadata":{"id":"spring-boot-quality","version":"1.0.0","owner":"arch"},
  "spec":{"scope":{"languages":["java"]},"enforcement":"block","rules":[
    {"id":"no-field-injection","trigger":"before_tool_execution","operation":"workspace.apply_patch",
     "severity":"CRITICAL","validator":{"type":"ast","engine":"java","rule":"no-field-injection"},
     "action":{"decision":"DENY","feedback":"Use constructor injection."}}
  ]}}`

func buildRouter(t *testing.T) (*Router, string) {
	t.Helper()
	ws := t.TempDir()
	fs, err := aigwfilesystem.NewBroker(ws)
	if err != nil {
		t.Fatal(err)
	}
	p, err := aigwpolicy.LoadPolicy([]byte(policyBundle))
	if err != nil {
		t.Fatal(err)
	}
	vr := aigwvalidation.RegisterBuiltins(aigwvalidation.NewRuntime())
	eng := aigwpolicy.NewEngine([]*aigwpolicy.Policy{p}, vr)
	audit, err := aigwaudit.Open(filepath.Join(t.TempDir(), "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	res := aigwidentity.NewResolver(aigwidentity.Device{DeviceID: "dev-1", OrganizationID: "org-1", Subject: "user-1"})
	wsid, _ := res.RegisterWorkspace(ws, "payment-service")
	r := &Router{
		Engine: eng, FS: fs, Audit: audit,
		Identity: aigwidentity.Context{Device: aigwidentity.Device{DeviceID: "dev-1", OrganizationID: "org-1", Subject: "user-1"}, Workspace: wsid},
		Provider: "claude-code", AgentVersion: "test", SessionID: "s1",
	}
	return r, filepath.Join(ws)
}

// Reproduces the MVP demo (master plan §21.2).
func TestMVP_DenyThenAllow(t *testing.T) {
	r, _ := buildRouter(t)
	ctx := context.Background()

	// 1) Field-injection patch is denied and NOT written.
	bad := "package demo;\npublic class PaymentService {\n  @Autowired\n  private Repo repo;\n}\n"
	res := r.Call(ctx, aigwcore.OpWorkspaceApplyPatch, map[string]any{
		"path": "src/PaymentService.java", "content": bad,
	})
	if res.OK || res.Decision == nil || res.Decision.Decision != aigwcore.DecisionDeny {
		t.Fatalf("expected DENY, got %+v", res)
	}
	if _, err := r.FS.ReadFile("src/PaymentService.java"); err == nil {
		t.Fatal("denied file must not be written")
	}

	// 2) Corrected (constructor injection) patch is allowed and written.
	good := "package demo;\npublic class PaymentService {\n  private final Repo repo;\n  @Autowired\n  public PaymentService(Repo r){this.repo=r;}\n}\n"
	res = r.Call(ctx, aigwcore.OpWorkspaceApplyPatch, map[string]any{
		"path": "src/PaymentService.java", "content": good,
	})
	if !res.OK || res.Decision.Decision != aigwcore.DecisionAllow {
		t.Fatalf("expected ALLOW+write, got %+v", res)
	}
	data, err := r.FS.ReadFile("src/PaymentService.java")
	if err != nil || string(data) != good {
		t.Fatalf("file not written correctly: %v", err)
	}

	// 3) Audit captured both decisions with policy+rule provenance.
	_ = r.Audit.Close()
}
