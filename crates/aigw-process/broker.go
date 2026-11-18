// Package aigwprocess is the process broker (master plan §8.2). The agent never
// receives a raw shell string; it may only invoke a registered command profile
// by name. Executables are looked up and pinned, arguments are validated
// against an allowlist (with '*' wildcards), and the process runs with a hard
// timeout. Network/memory confinement is delegated to aigw-sandbox (documented
// per-OS); this broker enforces the argv and timeout contract.
package aigwprocess

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"time"

	aigwsandbox "github.com/ai-coding-governance/aigw/crates/aigw-sandbox"
)

var (
	ErrUnknownProfile = errors.New("unknown command profile")
	ErrArgNotAllowed  = errors.New("arguments not permitted by profile allowlist")
	ErrExecNotFound   = errors.New("profile executable not found on PATH")
)

// Profile is a registered command profile.
type Profile struct {
	Executable       string   `json:"executable"`
	AllowedArguments []string `json:"allowed_arguments"`
	WorkingDirectory string   `json:"working_directory"` // "workspace" or absolute
	NetworkProfile   string   `json:"network_profile"`
	TimeoutSeconds   int      `json:"timeout_seconds"`
	MemoryLimitMB    int      `json:"memory_limit_mb"`
	Sandbox          bool     `json:"sandbox,omitempty"` // wrap in OS process sandbox
}

// Registry holds command profiles keyed by name.
type Registry struct {
	profiles map[string]Profile
}

type profileFile struct {
	CommandProfiles map[string]Profile `json:"command_profiles"`
}

// LoadRegistry parses a command-profiles JSON document.
func LoadRegistry(data []byte) (*Registry, error) {
	var pf profileFile
	if err := json.Unmarshal(data, &pf); err != nil {
		return nil, err
	}
	if pf.CommandProfiles == nil {
		pf.CommandProfiles = map[string]Profile{}
	}
	return &Registry{profiles: pf.CommandProfiles}, nil
}

// NewRegistry builds a registry from a map.
func NewRegistry(p map[string]Profile) *Registry { return &Registry{profiles: p} }

// Names returns the registered profile names.
func (r *Registry) Names() []string {
	out := make([]string, 0, len(r.profiles))
	for n := range r.profiles {
		out = append(out, n)
	}
	return out
}

// Get returns a profile.
func (r *Registry) Get(name string) (Profile, bool) {
	p, ok := r.profiles[name]
	return p, ok
}

// Result is the outcome of a profile run.
type Result struct {
	ExitCode   int           `json:"exit_code"`
	Stdout     string        `json:"stdout"`
	Stderr     string        `json:"stderr"`
	TimedOut   bool          `json:"timed_out"`
	DurationMS int64         `json:"duration_ms"`
	Duration   time.Duration `json:"-"`
}

// argsAllowed checks the joined argument string against the allowlist.
func argsAllowed(allow []string, args []string) bool {
	candidate := strings.Join(args, " ")
	for _, pat := range allow {
		if wildcardMatch(pat, candidate) {
			return true
		}
	}
	return false
}

// Run validates and executes a profile. workspaceRoot is used when the
// profile's working_directory is "workspace".
func (r *Registry) Run(ctx context.Context, name string, args []string, workspaceRoot string) (Result, error) {
	p, ok := r.profiles[name]
	if !ok {
		return Result{}, ErrUnknownProfile
	}
	if !argsAllowed(p.AllowedArguments, args) {
		return Result{}, ErrArgNotAllowed
	}
	execPath, err := exec.LookPath(p.Executable)
	if err != nil {
		return Result{}, ErrExecNotFound
	}

	timeout := time.Duration(p.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	workdir := workspaceRoot
	if p.WorkingDirectory != "workspace" && p.WorkingDirectory != "" {
		workdir = p.WorkingDirectory
	}
	name, argv := execPath, args
	var sandboxed bool
	if p.Sandbox {
		name, argv, sandboxed = aigwsandbox.Wrap(workdir, execPath, args)
	}
	_ = sandboxed
	cmd := exec.CommandContext(cctx, name, argv...)
	cmd.Dir = workdir
	// Minimal, non-inherited environment (no secret leakage; §15.5).
	cmd.Env = []string{"PATH=" + pathEnv(), "HOME=" + workspaceRoot}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	start := time.Now()
	runErr := cmd.Run()
	dur := time.Since(start)

	res := Result{
		Stdout:     stdout.String(),
		Stderr:     stderr.String(),
		Duration:   dur,
		DurationMS: dur.Milliseconds(),
	}
	if cctx.Err() == context.DeadlineExceeded {
		res.TimedOut = true
		res.ExitCode = -1
		return res, nil
	}
	if runErr != nil {
		var ee *exec.ExitError
		if errors.As(runErr, &ee) {
			res.ExitCode = ee.ExitCode()
			return res, nil
		}
		return res, runErr
	}
	res.ExitCode = 0
	return res, nil
}
