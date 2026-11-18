// Package aigwidentity resolves the trusted user, device and workspace context
// for a request (master plan §15.3, §18.4). Identity/workspace fields supplied
// by the agent are NEVER trusted for authorization; they are resolved here from
// local enrollment state and the registered workspace map.
package aigwidentity

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

var ErrWorkspaceNotRegistered = errors.New("workspace path is not registered")

// Device is the local, enrolled device identity.
type Device struct {
	DeviceID       string `json:"device_id"`
	OrganizationID string `json:"organization_id"`
	Subject        string `json:"authenticated_subject"`
}

// Workspace binds a filesystem root to a repository identity.
type Workspace struct {
	WorkspaceID  string `json:"workspace_id"`
	RepositoryID string `json:"repository_id"`
	Root         string `json:"root"`
}

// Context is the resolved, trusted identity context.
type Context struct {
	Device
	Workspace
}

// Resolver holds enrollment state and workspace registrations.
type Resolver struct {
	mu         sync.RWMutex
	device     Device
	workspaces map[string]Workspace // keyed by absolute, cleaned root
}

// NewResolver builds a resolver with a device identity.
func NewResolver(d Device) *Resolver {
	return &Resolver{device: d, workspaces: map[string]Workspace{}}
}

// LoadDevice reads a device identity JSON file (written at enrollment).
func LoadDevice(path string) (Device, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Device{}, err
	}
	var d Device
	return d, json.Unmarshal(data, &d)
}

// RegisterWorkspace registers a workspace root. The workspace id is derived
// deterministically from the absolute root so it is stable and not attacker
// controlled.
func (r *Resolver) RegisterWorkspace(root, repositoryID string) (Workspace, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return Workspace{}, err
	}
	abs = filepath.Clean(abs)
	sum := sha256.Sum256([]byte(abs))
	ws := Workspace{
		WorkspaceID:  "ws-" + hex.EncodeToString(sum[:8]),
		RepositoryID: repositoryID,
		Root:         abs,
	}
	r.mu.Lock()
	r.workspaces[abs] = ws
	r.mu.Unlock()
	return ws, nil
}

// Resolve returns the trusted context for a workspace root. It ignores any
// identity claimed by the agent.
func (r *Resolver) Resolve(root string) (Context, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return Context{}, err
	}
	abs = filepath.Clean(abs)
	r.mu.RLock()
	ws, ok := r.workspaces[abs]
	d := r.device
	r.mu.RUnlock()
	if !ok {
		return Context{}, ErrWorkspaceNotRegistered
	}
	return Context{Device: d, Workspace: ws}, nil
}
