// Package aigwdistribution — Signed policy bundle cache and Control Plane client.
//
// Verifies bundle signatures before activation, performs atomic activation, and honors offline grace/expiry and fail-closed behavior (master plan §12).
//
// Scaffold package: the exported surface is a stable placeholder; the
// implementation lands in the phase that owns this module (see root README).
package aigwdistribution

// CrateID is surfaced by `aigw doctor` for version/compatibility reporting.
const CrateID = "aigw-distribution"
