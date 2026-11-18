// A reference WASM/WASI validator plugin. Built with:
//
//	GOOS=wasip1 GOARCH=wasm go build -o ../plugin.wasm .
//
// Protocol (same as the subprocess host): read a ValidationContext JSON from
// stdin, write a ValidationResult JSON to stdout. This demo fails when the
// content contains the marker "FORBIDDEN".
package main

import (
	"encoding/json"
	"io"
	"os"
	"strings"
)

type ctx struct {
	Content []byte `json:"Content"`
	RuleID  string `json:"RuleID"`
}

type finding struct {
	RuleID   string `json:"rule_id"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

type result struct {
	Passed   bool      `json:"passed"`
	Findings []finding `json:"findings"`
}

func main() {
	in, _ := io.ReadAll(os.Stdin)
	var c ctx
	_ = json.Unmarshal(in, &c)
	r := result{Passed: true}
	if strings.Contains(string(c.Content), "FORBIDDEN") {
		r.Passed = false
		r.Findings = []finding{{RuleID: c.RuleID, Severity: "HIGH", Message: "forbidden marker found (wasm plugin)"}}
	}
	out, _ := json.Marshal(r)
	os.Stdout.Write(out)
}
