// Package aigwsandbox reports and (best-effort) applies OS-level isolation for
// controlled process execution (master plan §8, Risk 4). Enforcement primitives
// differ per OS, so capability is reported honestly rather than overclaimed: a
// missing primitive lowers the achievable enforcement level (§5.4).
package aigwsandbox

import (
	"runtime"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
)

// Capability describes what confinement the current OS backend can provide.
type Capability struct {
	OS                  string                    `json:"os"`
	FilesystemIsolation bool                      `json:"filesystem_isolation"`
	ProcessIsolation    bool                      `json:"process_isolation"`
	NetworkEgressPolicy bool                      `json:"network_egress_policy"`
	Mechanism           string                    `json:"mechanism"`
	MaxLevel            aigwcore.EnforcementLevel `json:"max_enforcement_level"`
	Notes               string                    `json:"notes"`
}

// Detect returns the sandbox capability for the running OS. These values are
// conservative defaults for the scaffold; a real deployment verifies them at
// runtime (e.g. Landlock/seccomp availability on the specific kernel).
func Detect() Capability {
	switch runtime.GOOS {
	case "linux":
		ll := LandlockAvailable()
		notes := "Landlock active (kernel >= 5.13)."
		if !ll {
			notes = "Landlock unavailable on this kernel; falls back to namespaces/container isolation."
		}
		return Capability{
			OS:                  "linux",
			FilesystemIsolation: ll,
			ProcessIsolation:    true,
			NetworkEgressPolicy: true,
			Mechanism:           "Landlock + namespaces + seccomp (or container)",
			MaxLevel:            aigwcore.EnforcementLevelE3,
			Notes:               notes,
		}
	case "darwin":
		return Capability{
			OS:                  "darwin",
			FilesystemIsolation: true,
			ProcessIsolation:    false,
			NetworkEgressPolicy: false,
			Mechanism:           "sandbox-exec profile (deprecated API) / containerized runner",
			MaxLevel:            aigwcore.EnforcementLevelE2,
			Notes:               "Full E3 on macOS typically needs a containerized or MDM-managed runner.",
		}
	case "windows":
		return Capability{
			OS:                  "windows",
			FilesystemIsolation: false,
			ProcessIsolation:    true,
			NetworkEgressPolicy: false,
			Mechanism:           "Job Objects + restricted token / WSL container",
			MaxLevel:            aigwcore.EnforcementLevelE2,
			Notes:               "Filesystem confinement generally delegated to a container.",
		}
	default:
		return Capability{
			OS:        runtime.GOOS,
			Mechanism: "none",
			MaxLevel:  aigwcore.EnforcementLevelE0,
			Notes:     "No sandbox backend for this OS; observe-only.",
		}
	}
}
