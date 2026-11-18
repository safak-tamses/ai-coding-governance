//go:build !linux

package aigwsandbox

// RestrictFilesystem is a no-op on non-Linux platforms: Landlock is a Linux LSM.
// On macOS, process confinement is provided by sandbox-exec (see Wrap); on
// Windows by Job Objects / a container runner. Detect() reports the real
// per-OS capability.
func RestrictFilesystem(_ []string, _ []string) error { return nil }

// LandlockAvailable is always false off Linux.
func LandlockAvailable() bool { return false }
