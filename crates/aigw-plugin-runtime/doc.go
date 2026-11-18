// Package aigwpluginruntime — WASM/WASI plugin runtime with capability grants and quotas.
//
// Loads signed plugin artifacts into an isolated runtime with CPU/memory/timeout limits and explicit filesystem/network capabilities (master plan §10.2).
//
// Scaffold package: the exported surface is a stable placeholder; the
// implementation lands in the phase that owns this module (see root README).
package aigwpluginruntime

// CrateID is surfaced by `aigw doctor` for version/compatibility reporting.
const CrateID = "aigw-plugin-runtime"
