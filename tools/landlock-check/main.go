//go:build linux

// Command landlock-check proves Landlock runtime enforcement on a real Linux
// kernel: after RestrictFilesystem, writes inside the allowed dir succeed and
// writes outside are denied. (master plan §8, §15.2)
package main

import (
	"fmt"
	"os"
	"path/filepath"

	aigwsandbox "github.com/ai-coding-governance/aigw/crates/aigw-sandbox"
)

func main() {
	if !aigwsandbox.LandlockAvailable() {
		fmt.Println("SKIP: Landlock not available on this kernel")
		os.Exit(0)
	}
	base := os.Getenv("LLBASE")
	if base == "" {
		base = "/var/tmp"
	}
	work := filepath.Join(base, "aigw-work")
	outside := filepath.Join(base, "aigw-outside")
	for _, d := range []string{work, outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			fmt.Println("mkdir error:", err)
			os.Exit(1)
		}
	}
	// Pre-restriction sanity: both writable.
	if err := os.WriteFile(filepath.Join(outside, "pre.txt"), []byte("x"), 0o644); err != nil {
		fmt.Println("pre-restriction write failed (env issue):", err)
		os.Exit(1)
	}

	if err := aigwsandbox.RestrictFilesystem([]string{work}, nil); err != nil {
		fmt.Println("apply error:", err)
		os.Exit(1)
	}
	inErr := os.WriteFile(filepath.Join(work, "ok.txt"), []byte("x"), 0o644)
	outErr := os.WriteFile(filepath.Join(outside, "escape.txt"), []byte("x"), 0o644)
	fmt.Printf("write inside allowed dir : err=%v\n", inErr)
	fmt.Printf("write outside allowed dir: err=%v\n", outErr)
	if inErr == nil && outErr != nil {
		fmt.Println("RESULT: LANDLOCK ENFORCED (inside allowed, outside denied) ✓")
		os.Exit(0)
	}
	fmt.Println("RESULT: NOT ENFORCED")
	os.Exit(2)
}
