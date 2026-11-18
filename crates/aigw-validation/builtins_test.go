package aigwvalidation

import (
	"context"
	"testing"
)

func TestJavaFieldInjection_Detects(t *testing.T) {
	src := `package demo;
import org.springframework.beans.factory.annotation.Autowired;
public class PaymentService {
    @Autowired
    private Repo repo;

    public void run() {}
}`
	res, err := JavaFieldInjection{}.Validate(context.Background(), ValidationContext{Content: []byte(src), RuleID: "no-field-injection", Resource: "PaymentService.java"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Passed {
		t.Fatal("expected field injection to be detected (not passed)")
	}
	if len(res.Findings) != 1 || res.Findings[0].Line != 4 {
		t.Fatalf("unexpected findings: %+v", res.Findings)
	}
}

func TestJavaFieldInjection_ConstructorIsAllowed(t *testing.T) {
	src := `public class PaymentService {
    private final Repo repo;
    @Autowired
    public PaymentService(Repo repo) { this.repo = repo; }
}`
	res, _ := JavaFieldInjection{}.Validate(context.Background(), ValidationContext{Content: []byte(src), RuleID: "no-field-injection"})
	if !res.Passed {
		t.Fatalf("constructor injection must pass, got findings: %+v", res.Findings)
	}
}

func TestSecretScan(t *testing.T) {
	src := `String key = "AKIAABCDEFGHIJKLMNOP";` + "\n" + `password = "hunter2hunter2"`
	res, _ := SecretScan{}.Validate(context.Background(), ValidationContext{Content: []byte(src), RuleID: "no-hardcoded-secrets"})
	if res.Passed {
		t.Fatal("expected secrets to be detected")
	}
	if len(res.Findings) < 2 {
		t.Fatalf("expected >=2 findings, got %d", len(res.Findings))
	}
}

func TestRuntimeFailClosedOnMissingValidator(t *testing.T) {
	rt := NewRuntime()
	res, _ := rt.Run(context.Background(), "nonexistent", ValidationContext{RuleID: "x"})
	if res.Passed {
		t.Fatal("missing validator must fail closed")
	}
}
