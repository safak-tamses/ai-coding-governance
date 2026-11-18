// Package aigwaudit — Local audit store and encrypted event queue (SQLite).
//
// Writes canonical audit events locally, applies data minimization/redaction, and batches to the Control Plane with retry/backpressure; fail-closed when unavailable per policy (master plan §13).
//
// Scaffold package: the exported surface is a stable placeholder; the
// implementation lands in the phase that owns this module (see root README).
package aigwaudit

// CrateID is surfaced by `aigw doctor` for version/compatibility reporting.
const CrateID = "aigw-audit"
