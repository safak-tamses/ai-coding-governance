package semgrep

import "testing"

func TestParseResults(t *testing.T) {
	data := []byte(`{"results":[{"check_id":"rule.x","path":"a.py","start":{"line":7},"extra":{"message":"eval is dangerous","severity":"ERROR"}}]}`)
	fs, err := ParseResults(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 1 || fs[0].Line != 7 || fs[0].Message == "" {
		t.Fatalf("unexpected: %+v", fs)
	}
}
