// Package aigwsandbox — OS-level isolation across Linux, macOS and Windows.
//
// Filesystem, process and network confinement via namespaces/seccomp/Landlock (Linux) and platform equivalents. Enforcement primitives differ per OS and are reported honestly (Risk 4).
//
// Scaffold package: the exported surface is a stable placeholder; the
// implementation lands in the phase that owns this module (see root README).
package aigwsandbox

// CrateID is surfaced by `aigw doctor` for version/compatibility reporting.
const CrateID = "aigw-sandbox"
