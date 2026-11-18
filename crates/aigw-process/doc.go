// Package aigwprocess — Process broker: argv-based execution of registered command profiles.
//
// No raw shell strings: fixed executable paths, parsed+validated arguments, timeouts and resource limits, launched inside the sandbox (master plan §8.2).
//
// Scaffold package: the exported surface is a stable placeholder; the
// implementation lands in the phase that owns this module (see root README).
package aigwprocess

// CrateID is surfaced by `aigw doctor` for version/compatibility reporting.
const CrateID = "aigw-process"
