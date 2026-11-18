package aigwexecution

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
)

// GitBroker runs git operations against the workspace, split by risk tier
// (master plan §8.3): read-only (status/diff/log), workspace-local (branch,
// commit) and remote mutation (push) which requires policy/approval.
type GitBroker struct {
	workdir string
}

// NewGitBroker binds a git broker to a workspace directory.
func NewGitBroker(workdir string) *GitBroker { return &GitBroker{workdir: workdir} }

func (g *GitBroker) run(ctx context.Context, args ...string) (string, error) {
	path, err := exec.LookPath("git")
	if err != nil {
		return "", errors.New("git not found on PATH")
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = g.workdir
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		if errb.Len() > 0 {
			return out.String(), errors.New(errb.String())
		}
		return out.String(), err
	}
	return out.String(), nil
}

// Status returns `git status --short` (read-only).
func (g *GitBroker) Status(ctx context.Context) (string, error) {
	return g.run(ctx, "status", "--short")
}

// Diff returns `git diff [ref]` (read-only).
func (g *GitBroker) Diff(ctx context.Context, ref string) (string, error) {
	if ref == "" {
		return g.run(ctx, "diff")
	}
	return g.run(ctx, "diff", ref)
}

// BranchCreate creates a branch (workspace-local mutation).
func (g *GitBroker) BranchCreate(ctx context.Context, name string) (string, error) {
	return g.run(ctx, "checkout", "-b", name)
}
