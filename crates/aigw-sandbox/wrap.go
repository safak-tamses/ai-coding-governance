package aigwsandbox

import (
	"fmt"
	"os/exec"
	"runtime"
)

// Wrap returns the command (name + args) that runs execPath/args under the
// platform's process sandbox, confining writes to workdir and denying network.
// The bool reports whether real confinement was applied; callers log it so an
// unavailable sandbox is never silently treated as enforcement (§5.4).
//
//   - darwin: sandbox-exec with an inline SBPL profile (deny default; allow
//     file-read*; allow file-write* only under workdir; network denied).
//   - linux: unshare -n (network namespace isolation) when available.
//   - others: no confinement.
func Wrap(workdir, execPath string, args []string) (string, []string, bool) {
	switch runtime.GOOS {
	case "darwin":
		if p, err := exec.LookPath("sandbox-exec"); err == nil {
			profile := darwinProfile(workdir)
			return p, append([]string{"-p", profile, execPath}, args...), true
		}
	case "linux":
		if p, err := exec.LookPath("unshare"); err == nil {
			// Network isolation; filesystem confinement needs Landlock/seccomp
			// (added with golang.org/x/sys in a hardened build).
			return p, append([]string{"-n", "--", execPath}, args...), true
		}
	}
	return execPath, args, false
}

func darwinProfile(workdir string) string {
	return fmt.Sprintf(`(version 1)
(deny default)
(allow process-fork)
(allow process-exec)
(allow sysctl-read)
(allow file-read*)
(allow file-write* (subpath %q))
(allow file-write-data (literal "/dev/null") (literal "/dev/stdout") (literal "/dev/stderr"))
(deny network*)`, workdir)
}
