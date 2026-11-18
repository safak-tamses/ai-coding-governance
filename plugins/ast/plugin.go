// Package ast is the AST validator plugin (master plan §10.4). It provides the
// Java `no-field-injection` rule by delegating to the in-process reference
// implementation in aigw-validation. A future version compiles to a sandboxed
// WASM/subprocess artifact (see aigw-plugin-runtime).
package ast

import (
	"context"

	aigwvalidation "github.com/ai-coding-governance/aigw/crates/aigw-validation"
)

const ID = "ast"

// Plugin implements aigwvalidation.Validator for the "ast" type.
type Plugin struct {
	java aigwvalidation.JavaFieldInjection
}

func (Plugin) ID() string      { return "ast.java" }
func (Plugin) Version() string { return "0.1.0" }

// Validate dispatches by engine param; today only the Java engine is wired.
func (p Plugin) Validate(ctx context.Context, vc aigwvalidation.ValidationContext) (aigwvalidation.ValidationResult, error) {
	return p.java.Validate(ctx, vc)
}

var _ aigwvalidation.Validator = Plugin{}
