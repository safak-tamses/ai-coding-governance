// Package aigwpolicy — Policy runtime: deterministic evaluation of corporate rules.
//
// Loads YAML policies, compiles them, evaluates ALLOW/DENY/APPROVAL/TRANSFORM via an OPA/Rego- or Cedar-like engine, and resolves scope precedence (org→BU→dept→project→repo→lang). Critical security deny rules cannot be overridden by a lower-scope allow (master plan §9).
//
// Scaffold package: the exported surface is a stable placeholder; the
// implementation lands in the phase that owns this module (see root README).
package aigwpolicy

// CrateID is surfaced by `aigw doctor` for version/compatibility reporting.
const CrateID = "aigw-policy"
