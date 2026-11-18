// Package aigwexecution — Tool router and execution broker.
//
// Takes a normalized request plus a policy decision and dispatches ALLOW operations to the filesystem/process/git brokers, honoring post-execution obligations (master plan §7.2).
//
// Scaffold package: the exported surface is a stable placeholder; the
// implementation lands in the phase that owns this module (see root README).
package aigwexecution

// CrateID is surfaced by `aigw doctor` for version/compatibility reporting.
const CrateID = "aigw-execution"
