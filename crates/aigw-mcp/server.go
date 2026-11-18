// Package aigwmcp is a minimal Model Context Protocol server (master plan §4.2)
// that exposes the gateway's canonical tool set to agents over a JSON-RPC 2.0
// stdio transport (LSP-style Content-Length framing). Every tools/call is
// routed through the execution router, so each tool invocation is policy-gated
// and audited. MCP is the common interface, not the sole enforcement mechanism
// (ADR-003).
package aigwmcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
	aigwexecution "github.com/ai-coding-governance/aigw/crates/aigw-execution"
)

// Server serves MCP over a stdio-like transport.
type Server struct {
	router *aigwexecution.Router
}

// NewServer builds an MCP server backed by the execution router.
func NewServer(r *aigwexecution.Router) *Server { return &Server{router: r} }

// tool describes one exposed canonical tool.
type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	op          aigwcore.CanonicalOperation
}

func objSchema(required []string, props map[string]any) map[string]any {
	return map[string]any{"type": "object", "required": required, "properties": props}
}

func (s *Server) tools() []tool {
	str := map[string]any{"type": "string"}
	return []tool{
		{Name: "workspace.read_file", Description: "Read a workspace file", op: aigwcore.OpWorkspaceReadFile,
			InputSchema: objSchema([]string{"path"}, map[string]any{"path": str})},
		{Name: "workspace.list_files", Description: "List workspace files", op: aigwcore.OpWorkspaceListFiles,
			InputSchema: objSchema(nil, map[string]any{"glob": str})},
		{Name: "workspace.search", Description: "Search workspace", op: aigwcore.OpWorkspaceSearch,
			InputSchema: objSchema([]string{"query"}, map[string]any{"query": str})},
		{Name: "workspace.create_file", Description: "Create a file (policy-gated)", op: aigwcore.OpWorkspaceCreateFile,
			InputSchema: objSchema([]string{"path", "content"}, map[string]any{"path": str, "content": str})},
		{Name: "workspace.apply_patch", Description: "Replace file contents (policy-gated)", op: aigwcore.OpWorkspaceApplyPatch,
			InputSchema: objSchema([]string{"path", "content"}, map[string]any{"path": str, "content": str, "base_hash": str})},
		{Name: "process.run_profile", Description: "Run a registered command profile (policy-gated)", op: aigwcore.OpProcessRunProfile,
			InputSchema: objSchema([]string{"profile"}, map[string]any{"profile": str, "args": map[string]any{"type": "array", "items": str}})},
		{Name: "git.status", Description: "git status", op: aigwcore.OpGitStatus, InputSchema: objSchema(nil, map[string]any{})},
		{Name: "git.diff", Description: "git diff", op: aigwcore.OpGitDiff, InputSchema: objSchema(nil, map[string]any{"ref": str})},
		{Name: "policy.explain", Description: "Explain a policy rule", op: aigwcore.OpPolicyExplain,
			InputSchema: objSchema([]string{"rule"}, map[string]any{"rule": str})},
	}
}

// --- JSON-RPC types ---------------------------------------------------------

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve reads framed JSON-RPC messages from in and writes responses to out
// until EOF or ctx cancellation.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	br := bufio.NewReader(in)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		msg, err := readMessage(br)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		var req rpcRequest
		if err := json.Unmarshal(msg, &req); err != nil {
			_ = writeMessage(out, rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}})
			continue
		}
		resp := s.dispatch(ctx, req)
		if req.ID == nil { // notification: no response
			continue
		}
		if err := writeMessage(out, resp); err != nil {
			return err
		}
	}
}

func (s *Server) dispatch(ctx context.Context, req rpcRequest) rpcResponse {
	base := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		base.Result = map[string]any{
			"protocolVersion": "2024-11-05",
			"serverInfo":      map[string]any{"name": "aigw-gateway", "version": "0.1.0"},
			"capabilities":    map[string]any{"tools": map[string]any{}},
		}
	case "tools/list":
		base.Result = map[string]any{"tools": s.tools()}
	case "tools/call":
		base.Result, base.Error = s.callTool(ctx, req.Params)
	case "ping":
		base.Result = map[string]any{}
	default:
		base.Error = &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}
	return base
}

func (s *Server) callTool(ctx context.Context, params json.RawMessage) (any, *rpcError) {
	var p struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, &rpcError{Code: -32602, Message: "invalid params"}
	}
	var op aigwcore.CanonicalOperation
	for _, t := range s.tools() {
		if t.Name == p.Name {
			op = t.op
			break
		}
	}
	if op == "" {
		return nil, &rpcError{Code: -32602, Message: "unknown tool: " + p.Name}
	}
	result := s.router.Call(ctx, op, p.Arguments)

	// Render a human-readable text block + the structured result (MCP content).
	text := renderResult(result)
	return map[string]any{
		"content":           []map[string]any{{"type": "text", "text": text}},
		"isError":           !result.OK,
		"structuredContent": result,
	}, nil
}

func renderResult(r aigwexecution.ToolResult) string {
	var b strings.Builder
	if r.Decision != nil && r.Decision.Decision != aigwcore.DecisionAllow {
		fmt.Fprintf(&b, "DECISION: %s", r.Decision.Decision)
		if r.Decision.RuleID != "" {
			fmt.Fprintf(&b, " [rule=%s sev=%s]", r.Decision.RuleID, r.Decision.Severity)
		}
		if r.Decision.Feedback != "" {
			fmt.Fprintf(&b, "\n%s", r.Decision.Feedback)
		}
		return b.String()
	}
	if r.Error != "" {
		return "ERROR: " + r.Error
	}
	data, _ := json.Marshal(r.Data)
	return string(data)
}

// --- Content-Length framing -------------------------------------------------

func readMessage(br *bufio.Reader) ([]byte, error) {
	var contentLength int
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break // end of headers
		}
		if strings.HasPrefix(strings.ToLower(line), "content-length:") {
			v := strings.TrimSpace(line[len("content-length:"):])
			n, err := strconv.Atoi(v)
			if err != nil {
				return nil, fmt.Errorf("bad Content-Length: %q", v)
			}
			contentLength = n
		}
	}
	if contentLength <= 0 {
		return nil, fmt.Errorf("missing Content-Length")
	}
	buf := make([]byte, contentLength)
	if _, err := io.ReadFull(br, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

func writeMessage(out io.Writer, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(out, "Content-Length: %d\r\n\r\n", len(body)); err != nil {
		return err
	}
	_, err = out.Write(body)
	return err
}
