package aigwprocess

import "os"

// pathEnv returns the current PATH so looked-up executables remain runnable
// while the rest of the environment is withheld from the child process.
func pathEnv() string { return os.Getenv("PATH") }

// wildcardMatch reports whether s matches pattern, where '*' matches any run of
// characters (including spaces and separators). Everything else is literal.
func wildcardMatch(pattern, s string) bool {
	// Iterative two-pointer backtracking matcher.
	var star int = -1
	var mark int
	i, j := 0, 0
	for i < len(s) {
		if j < len(pattern) && (pattern[j] == s[i]) {
			i++
			j++
		} else if j < len(pattern) && pattern[j] == '*' {
			star = j
			mark = i
			j++
		} else if star != -1 {
			j = star + 1
			mark++
			i = mark
		} else {
			return false
		}
	}
	for j < len(pattern) && pattern[j] == '*' {
		j++
	}
	return j == len(pattern)
}
