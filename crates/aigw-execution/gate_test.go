package aigwexecution

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRunGate(t *testing.T) {
	// Compiled policy dir with the field-injection rule.
	polDir := t.TempDir()
	policy := `{"apiVersion":"aigateway.io/v1","kind":"Policy","metadata":{"id":"sb","version":"1.0.0","owner":"a"},
      "spec":{"scope":{"languages":["java"]},"rules":[
        {"id":"no-field-injection","trigger":"before_tool_execution","operation":"workspace.apply_patch",
         "severity":"CRITICAL","validator":{"type":"ast","engine":"java"},
         "action":{"decision":"DENY","feedback":"Use constructor injection."}}]}}`
	if err := os.WriteFile(filepath.Join(polDir, "sb.json"), []byte(policy), 0o644); err != nil {
		t.Fatal(err)
	}
	engine, err := BuildEngine(polDir)
	if err != nil {
		t.Fatal(err)
	}

	ws := t.TempDir()
	_ = os.MkdirAll(filepath.Join(ws, "src"), 0o755)
	bad := filepath.Join(ws, "src", "Bad.java")
	_ = os.WriteFile(bad, []byte("public class Bad {\n  @Autowired\n  private Repo r;\n}"), 0o644)
	good := filepath.Join(ws, "src", "Good.java")
	_ = os.WriteFile(good, []byte("public class Good {\n  private final Repo r;\n  @Autowired\n  public Good(Repo r){this.r=r;}\n}"), 0o644)

	viols, err := RunGate(context.Background(), engine, ws, []string{"src/Bad.java", "src/Good.java"})
	if err != nil {
		t.Fatal(err)
	}
	if len(viols) != 1 || viols[0].File != "src/Bad.java" || viols[0].RuleID != "no-field-injection" {
		t.Fatalf("expected 1 violation on Bad.java, got %+v", viols)
	}
}
