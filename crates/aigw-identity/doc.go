// Package aigwidentity — Identity context: user, device and workspace resolution.
//
// Resolves authenticated subject, device identity (mTLS) and registered workspace from trusted sources — never from agent-supplied fields (master plan §15.3).
//
// Scaffold package: the exported surface is a stable placeholder; the
// implementation lands in the phase that owns this module (see root README).
package aigwidentity

// CrateID is surfaced by `aigw doctor` for version/compatibility reporting.
const CrateID = "aigw-identity"
