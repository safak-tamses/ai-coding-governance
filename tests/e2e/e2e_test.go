// Package e2e drives the gateway end to end as an MCP client over an in-memory
// connection (master plan §21.2 MVP demo, §21.3, Phase 4 "Continue + Ollama tool
// call reaches the Gateway"). The test acts as a provider-agnostic MCP agent, so
// it covers the Claude Code / Copilot / Continue+Ollama tool-call path equally.
package e2e

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	aigwexecution "github.com/ai-coding-governance/aigw/crates/aigw-execution"
	aigwidentity "github.com/ai-coding-governance/aigw/crates/aigw-identity"
	aigwmcp "github.com/ai-coding-governance/aigw/crates/aigw-mcp"
)

const fieldInjectionPolicy = `{"apiVersion":"aigateway.io/v1","kind":"Policy","metadata":{"id":"sb","version":"1.0.0","owner":"a"},
"spec":{"scope":{"languages":["java"]},"rules":[
 {"id":"no-field-injection","trigger":"before_tool_execution","operation":"workspace.apply_patch",
  "severity":"CRITICAL","validator":{"type":"ast","engine":"java"},
  "action":{"decision":"DENY","feedback":"Use constructor injection."}}]}}`

func startGateway(t *testing.T, provider string) net.Conn {
	t.Helper()
	polDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(polDir, "sb.json"), []byte(fieldInjectionPolicy), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := aigwexecution.Build(aigwexecution.Config{
		WorkspaceRoot: t.TempDir(),
		PolicyDir:     polDir,
		AuditPath:     filepath.Join(t.TempDir(), "audit.jsonl"),
		Provider:      provider,
		Device:        aigwidentity.Device{DeviceID: "d", OrganizationID: "o", Subject: "u"},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := aigwmcp.NewServer(r)
	client, server := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _ = srv.Serve(ctx, server, server) }()
	return client
}

func writeFrame(c net.Conn, v any) error {
	body, _ := json.Marshal(v)
	if _, err := fmt.Fprintf(c, "Content-Length: %d\r\n\r\n", len(body)); err != nil {
		return err
	}
	_, err := c.Write(body)
	return err
}

func readFrame(br *bufio.Reader) (map[string]any, error) {
	var n int
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if strings.HasPrefix(strings.ToLower(line), "content-length:") {
			n, _ = strconv.Atoi(strings.TrimSpace(line[len("content-length:"):]))
		}
	}
	buf := make([]byte, n)
	if _, err := readFull(br, buf); err != nil {
		return nil, err
	}
	var m map[string]any
	return m, json.Unmarshal(buf, &m)
}

func readFull(br *bufio.Reader, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := br.Read(buf[total:])
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

func runScenario(t *testing.T, provider string) {
	conn := startGateway(t, provider)
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	br := bufio.NewReader(conn)

	// initialize
	if err := writeFrame(conn, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"}); err != nil {
		t.Fatal(err)
	}
	if _, err := readFrame(br); err != nil {
		t.Fatal(err)
	}

	// tools/call apply_patch with field injection -> must be DENIED
	call := map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/call",
		"params": map[string]any{"name": "workspace.apply_patch", "arguments": map[string]any{
			"path": "src/P.java", "content": "public class P {\n  @Autowired\n  private Repo r;\n}",
		}}}
	if err := writeFrame(conn, call); err != nil {
		t.Fatal(err)
	}
	resp, err := readFrame(br)
	if err != nil {
		t.Fatal(err)
	}
	result, _ := resp["result"].(map[string]any)
	if result == nil {
		t.Fatalf("no result: %v", resp)
	}
	if isErr, _ := result["isError"].(bool); !isErr {
		t.Fatalf("expected isError=true (DENY), got %v", result)
	}
	content, _ := result["content"].([]any)
	text := ""
	if len(content) > 0 {
		if m, ok := content[0].(map[string]any); ok {
			text, _ = m["text"].(string)
		}
	}
	if !strings.Contains(text, "constructor injection") {
		t.Fatalf("expected constructor-injection feedback, got %q", text)
	}
}

func TestMVPToolCallOverMCP(t *testing.T) { runScenario(t, "claude-code") }

// Phase 4 acceptance: a Continue+Ollama agent's tool call reaches the Gateway
// tool and is governed identically (provider-agnostic path).
func TestContinueOllamaToolCallReachesGateway(t *testing.T) { runScenario(t, "continue") }
