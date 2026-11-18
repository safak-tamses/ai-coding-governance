// Package aigwvalidation defines the Validator contract and a runtime that
// dispatches AST, static-analysis, security and other validators, collecting
// structured findings and evidence (master plan §10).
//
// Validators are designed to run inside the WASM/WASI plugin sandbox
// (aigw-plugin-runtime) — never loaded as trusted native code into the gateway
// process (§10.2). The builtin validators here are in-process reference
// implementations used by the MVP (Java field injection, secret scan).
package aigwvalidation

import (
	"context"
	"errors"
	"fmt"
	"sync"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

// ValidatorError is returned by validators.
type ValidatorError struct{ What string }

func (e ValidatorError) Error() string {
	return fmt.Sprintf("validator: %s: %v", e.What, aigwcore.ErrNotImplemented)
}

// NotImplemented is a convenience constructor for scaffold validators.
func NotImplemented(what string) error { return ValidatorError{What: what} }

// ErrInvalidEvidence is returned when a validator produces unverifiable output.
var ErrInvalidEvidence = errors.New("validator produced invalid or unverifiable evidence")

// ValidationContext is the input handed to a validator: the artifact(s) under
// review plus the originating request and rule parameters. Real contexts also
// carry a cancellation deadline and capability grants (§10.3).
type ValidationContext struct {
	Request  aigwcore.CanonicalRequest
	Resource string
	Content  []byte
	RuleID   string
	Params   map[string]any
}

// Finding is a single structured validator result.
type Finding struct {
	RuleID   string            `json:"rule_id"`
	Severity aigwcore.Severity `json:"severity"`
	Message  string            `json:"message"`
	File     string            `json:"file,omitempty"`
	Line     int               `json:"line,omitempty"`
	Evidence string            `json:"evidence,omitempty"`
}

// ValidationResult is the outcome of a validator run. Passed == false means the
// policy rule's action (DENY/APPROVAL/REMEDIATE) applies.
type ValidationResult struct {
	Passed   bool      `json:"passed"`
	Findings []Finding `json:"findings"`
}

// Validator is the plugin contract (master plan §10.3).
type Validator interface {
	ID() string
	Version() string
	Validate(ctx context.Context, vc ValidationContext) (ValidationResult, error)
}

// Runtime holds registered validators keyed by their "type" (the policy
// rule's validator.type field) and dispatches validation requests to them.
type Runtime struct {
	mu  sync.RWMutex
	reg map[string]Validator
}

// NewRuntime returns an empty validator runtime.
func NewRuntime() *Runtime {
	return &Runtime{reg: make(map[string]Validator)}
}

// Register adds a validator under a type key (e.g. "ast", "security"). It is
// safe for concurrent use.
func (r *Runtime) Register(typeKey string, v Validator) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reg[typeKey] = v
}

// Get returns the validator registered for a type key.
func (r *Runtime) Get(typeKey string) (Validator, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	v, ok := r.reg[typeKey]
	return v, ok
}

// Run dispatches to the validator registered under typeKey. A missing
// validator is treated as fail-closed per policy risk class: it returns a
// not-passed result with a finding rather than silently passing (§12.4).
func (r *Runtime) Run(ctx context.Context, typeKey string, vc ValidationContext) (ValidationResult, error) {
	v, ok := r.Get(typeKey)
	if !ok {
		return ValidationResult{
			Passed: false,
			Findings: []Finding{{
				RuleID:   vc.RuleID,
				Severity: aigwcore.SeverityHigh,
				Message:  fmt.Sprintf("no validator registered for type %q (fail-closed)", typeKey),
			}},
		}, nil
	}
	return v.Validate(ctx, vc)
}
