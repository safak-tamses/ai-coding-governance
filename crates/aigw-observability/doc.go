// Package aigwobservability — OpenTelemetry metrics, traces and structured logs.
//
// Instruments tool-execution and policy-evaluation latency, validator duration, queue depth, adapter health and policy distribution lag (master plan §13.3).
//
// Scaffold package: the exported surface is a stable placeholder; the
// implementation lands in the phase that owns this module (see root README).
package aigwobservability

// CrateID is surfaced by `aigw doctor` for version/compatibility reporting.
const CrateID = "aigw-observability"
