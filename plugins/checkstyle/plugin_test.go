package checkstyle

import (
	"context"
	"testing"

	aigwvalidation "github.com/ai-coding-governance/aigw/crates/aigw-validation"
)

const report = `<?xml version="1.0"?>
<checkstyle version="10.0">
  <file name="A.java">
    <error line="3" column="5" severity="error" message="Missing Javadoc" source="x"/>
    <error line="9" column="1" severity="warning" message="Line too long" source="y"/>
  </file>
</checkstyle>`

func TestParse(t *testing.T) {
	fs, err := Parse([]byte(report))
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 2 || fs[0].Line != 3 {
		t.Fatalf("unexpected: %+v", fs)
	}
}

func TestValidateFailsOnError(t *testing.T) {
	res, _ := Plugin{}.Validate(context.Background(), aigwvalidation.ValidationContext{Content: []byte(report), RuleID: "cs"})
	if res.Passed {
		t.Fatal("error-severity violation must fail")
	}
}
