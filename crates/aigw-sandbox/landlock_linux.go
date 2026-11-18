//go:build linux

package aigwsandbox

import (
	"os"
	"strings"

	"github.com/landlock-lsm/go-landlock/landlock"
)

// RestrictFilesystem applies a Linux Landlock ruleset to the current thread and
// its future children (master plan §8, §15.2): the process may read common
// system paths plus readable[], and may only write under writable[]. BestEffort
// degrades gracefully on kernels without Landlock (< 5.13); Detect() reports the
// achieved capability honestly (§5.4). Non-existent system paths (which vary by
// distro/arch, e.g. /lib64) are filtered out so the ruleset applies cleanly.
func RestrictFilesystem(writable []string, readable []string) error {
	ro := existingDirs(append([]string{"/usr", "/bin", "/sbin", "/lib", "/lib64", "/etc"}, readable...))
	rw := existingDirs(writable)
	return landlock.V3.BestEffort().RestrictPaths(
		landlock.RODirs(ro...),
		landlock.RWDirs(rw...),
	)
}

func existingDirs(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

// LandlockAvailable reports whether Landlock is usable here by reading the
// kernel's enabled-LSM list. This is a pure probe: it must NOT call
// RestrictPaths, because an empty ruleset would itself lock the process out of
// all writes as a side effect.
func LandlockAvailable() bool {
	data, err := os.ReadFile("/sys/kernel/security/lsm")
	if err != nil {
		return false
	}
	for _, lsm := range strings.Split(strings.TrimSpace(string(data)), ",") {
		if lsm == "landlock" {
			return true
		}
	}
	return false
}
