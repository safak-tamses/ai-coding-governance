// Package aigwfilesystem is the controlled, workspace-bounded filesystem broker
// (master plan §8.1). Filesystem operations are never handed to the agent
// process directly: every path is normalized, canonicalized, checked for
// symlink/junction escape and traversal, writes go through a temp-staged atomic
// commit, and mutations use optimistic concurrency (base hash) to defeat TOCTOU.
package aigwfilesystem

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrOutsideWorkspace = errors.New("path escapes workspace root")
	ErrExists           = errors.New("file already exists")
	ErrHashMismatch     = errors.New("base hash mismatch (file changed concurrently)")
	ErrNotRegular       = errors.New("not a regular file")
)

// Broker guards a single registered workspace root.
type Broker struct {
	root string // absolute, symlink-resolved
}

// NewBroker registers a workspace root. The root must exist.
func NewBroker(root string) (*Broker, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(real)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("workspace root %q is not a directory", root)
	}
	return &Broker{root: real}, nil
}

// Root returns the resolved workspace root.
func (b *Broker) Root() string { return b.root }

// resolve validates rel and returns the absolute path. It rejects traversal and
// any path that, once existing components are symlink-resolved, lands outside
// the workspace root.
func (b *Broker) resolve(rel string) (string, error) {
	if filepath.IsAbs(rel) {
		return "", ErrOutsideWorkspace
	}
	// Reject any explicit parent-directory element outright (predictable and
	// strict), rather than silently clamping it to the root.
	for _, part := range strings.FieldsFunc(rel, func(r rune) bool { return r == '/' || r == '\\' }) {
		if part == ".." {
			return "", ErrOutsideWorkspace
		}
	}
	clean := filepath.Clean("/" + rel) // force rel
	abs := filepath.Join(b.root, clean)
	// Lexical containment check.
	r, err := filepath.Rel(b.root, abs)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(os.PathSeparator)) {
		return "", ErrOutsideWorkspace
	}
	// Symlink containment: resolve the deepest existing ancestor and re-check.
	anc := abs
	for {
		if _, err := os.Lstat(anc); err == nil {
			real, err := filepath.EvalSymlinks(anc)
			if err != nil {
				return "", err
			}
			rr, err := filepath.Rel(b.root, real)
			if err != nil || rr == ".." || strings.HasPrefix(rr, ".."+string(os.PathSeparator)) {
				return "", ErrOutsideWorkspace
			}
			break
		}
		parent := filepath.Dir(anc)
		if parent == anc {
			break
		}
		anc = parent
	}
	return abs, nil
}

func hashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Hash returns the sha256 of a file's current contents.
func (b *Broker) Hash(rel string) (string, error) {
	data, err := b.ReadFile(rel)
	if err != nil {
		return "", err
	}
	return hashBytes(data), nil
}

// ReadFile returns the contents of a workspace file.
func (b *Broker) ReadFile(rel string) ([]byte, error) {
	abs, err := b.resolve(rel)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, ErrNotRegular
	}
	return os.ReadFile(abs)
}

// ListFiles returns workspace-relative paths of regular files matching glob
// (empty glob = all files).
func (b *Broker) ListFiles(glob string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(b.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(b.root, p)
		if glob != "" {
			ok, _ := filepath.Match(glob, filepath.Base(p))
			if !ok {
				return nil
			}
		}
		out = append(out, rel)
		return nil
	})
	return out, err
}

// Match is a search hit.
type Match struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// Search does a simple substring search across workspace files.
func (b *Broker) Search(query string) ([]Match, error) {
	files, err := b.ListFiles("")
	if err != nil {
		return nil, err
	}
	var hits []Match
	for _, f := range files {
		data, err := b.ReadFile(f)
		if err != nil {
			continue
		}
		for i, line := range strings.Split(string(data), "\n") {
			if strings.Contains(line, query) {
				hits = append(hits, Match{File: f, Line: i + 1, Text: strings.TrimSpace(line)})
			}
		}
	}
	return hits, nil
}

// atomicWrite writes content to a temp file in the same directory then renames.
func atomicWrite(abs string, content []byte, perm os.FileMode) error {
	dir := filepath.Dir(abs)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".aigw-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op if rename succeeded
	if _, err := tmp.Write(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return err
	}
	return os.Rename(tmpName, abs)
}

// CreateFile writes a new file; it fails if the file already exists.
func (b *Broker) CreateFile(rel string, content []byte) error {
	abs, err := b.resolve(rel)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(abs); err == nil {
		return ErrExists
	}
	return atomicWrite(abs, content, 0o644)
}

// ApplyPatch replaces a file's contents atomically, guarded by base hash
// (optimistic concurrency). Pass baseHash == "" to bypass the guard only for a
// file that is expected not to exist yet.
func (b *Broker) ApplyPatch(rel string, newContent []byte, baseHash string) error {
	abs, err := b.resolve(rel)
	if err != nil {
		return err
	}
	cur, err := os.ReadFile(abs)
	switch {
	case err == nil:
		if baseHash != "" && hashBytes(cur) != baseHash {
			return ErrHashMismatch
		}
	case errors.Is(err, os.ErrNotExist):
		if baseHash != "" {
			return ErrHashMismatch
		}
	default:
		return err
	}
	return atomicWrite(abs, newContent, 0o644)
}

// Delete removes a workspace file.
func (b *Broker) Delete(rel string) error {
	abs, err := b.resolve(rel)
	if err != nil {
		return err
	}
	return os.Remove(abs)
}

// Move renames within the workspace (both sides validated).
func (b *Broker) Move(srcRel, dstRel string) error {
	src, err := b.resolve(srcRel)
	if err != nil {
		return err
	}
	dst, err := b.resolve(dstRel)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(dst); err == nil {
		return ErrExists
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.Rename(src, dst)
}
