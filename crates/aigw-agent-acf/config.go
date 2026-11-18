package aigwacf

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Config helpers shared by native adapters: idempotent, backup-first edits of
// the agent's own configuration files (master plan §5.2). Adapters compose
// these rather than re-implementing JSON/TOML merging.

// BackupFile copies path to a timestamped sibling before it is modified.
// Returns "" when there was nothing to back up.
func BackupFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	bak := path + ".aigw-backup-" + time.Now().UTC().Format("20060102T150405Z")
	return bak, os.WriteFile(bak, data, 0o644)
}

// ReadJSONObject reads a JSON object file, returning an empty map if absent.
func ReadJSONObject(path string) (map[string]any, error) {
	m := map[string]any{}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return m, nil
		}
		return nil, err
	}
	if len(data) == 0 {
		return m, nil
	}
	return m, json.Unmarshal(data, &m)
}

// WriteJSONObject writes a JSON object, creating parent dirs.
func WriteJSONObject(path string, m map[string]any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// WriteFileString writes text content, creating parent dirs and backing up.
func WriteFileString(path, content string) (string, error) {
	bak, err := BackupFile(path)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return bak, os.WriteFile(path, []byte(content), 0o644)
}

// nestedMap returns doc[key] as a map, creating it if missing.
func nestedMap(doc map[string]any, key string) map[string]any {
	if m, ok := doc[key].(map[string]any); ok {
		return m
	}
	m := map[string]any{}
	doc[key] = m
	return m
}

// MCPServerEntry is the standard shape most agents use for an MCP stdio server.
func MCPServerEntry(command, workspace, provider string) map[string]any {
	return map[string]any{
		"command": command,
		"args":    []string{"serve", "--workspace", workspace, "--provider", provider},
	}
}

// InstallMCPServer merges an MCP server entry into a JSON config at the given
// top-level container key (e.g. "mcpServers", "context_servers"). It backs up
// the file first and is idempotent. Returns (backupPath, error).
func InstallMCPServer(path, containerKey, serverName string, entry map[string]any) (string, error) {
	bak, err := BackupFile(path)
	if err != nil {
		return "", err
	}
	doc, err := ReadJSONObject(path)
	if err != nil {
		return "", err
	}
	servers := nestedMap(doc, containerKey)
	servers[serverName] = entry
	return bak, WriteJSONObject(path, doc)
}

// MCPServerRegistered reports whether serverName exists under containerKey.
func MCPServerRegistered(path, containerKey, serverName string) bool {
	doc, err := ReadJSONObject(path)
	if err != nil {
		return false
	}
	servers, ok := doc[containerKey].(map[string]any)
	if !ok {
		return false
	}
	_, ok = servers[serverName]
	return ok
}
