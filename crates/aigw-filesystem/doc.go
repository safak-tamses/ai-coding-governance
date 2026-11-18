// Package aigwfilesystem — Filesystem broker: controlled, workspace-bounded file access.
//
// Path normalization/canonicalization, symlink & junction guard, traversal protection, hash/optimistic-concurrency checks, temp-staged patch apply, atomic write and rollback (master plan §8.1).
//
// Scaffold package: the exported surface is a stable placeholder; the
// implementation lands in the phase that owns this module (see root README).
package aigwfilesystem

// CrateID is surfaced by `aigw doctor` for version/compatibility reporting.
const CrateID = "aigw-filesystem"
