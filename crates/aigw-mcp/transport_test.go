package aigwmcp

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"testing"
	"time"

	aigwexecution "github.com/ai-coding-governance/aigw/crates/aigw-execution"
)

func TestUnixSocketTransport(t *testing.T) {
	ws := t.TempDir()
	r, err := aigwexecution.Build(aigwexecution.Config{
		WorkspaceRoot: ws,
		AuditPath:     filepath.Join(t.TempDir(), "audit.jsonl"),
		Provider:      "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(r)
	sock := filepath.Join(t.TempDir(), "aigw.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = srv.ServeUnix(ctx, sock) }()

	// Wait for the socket to be ready.
	var conn net.Conn
	for i := 0; i < 50; i++ {
		if c, err := net.Dial("unix", sock); err == nil {
			conn = c
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if conn == nil {
		t.Fatal("socket never became ready")
	}
	defer conn.Close()

	// Send initialize over the socket.
	if err := writeMessage(conn, rpcRequest{JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: "initialize"}); err != nil {
		t.Fatal(err)
	}
	msg, err := readMessage(bufio.NewReader(conn))
	if err != nil {
		t.Fatal(err)
	}
	var resp rpcResponse
	if err := json.Unmarshal(msg, &resp); err != nil {
		t.Fatal(err)
	}
	m, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatalf("unexpected result: %v", resp.Result)
	}
	if _, ok := m["serverInfo"]; !ok {
		t.Fatalf("initialize response missing serverInfo: %v", m)
	}
}
