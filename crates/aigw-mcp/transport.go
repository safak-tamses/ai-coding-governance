package aigwmcp

import (
	"context"
	"net"
	"os"
)

// Unix-socket / IPC transport for the MCP gateway (master plan §7.1, Phase 2
// "IPC/transport decision: localhost socket / Unix socket / named pipe"). In
// addition to stdio, the gateway can accept JSON-RPC over a local socket so
// multiple agent processes share one governance runtime.

// ServeListener accepts connections and serves MCP (JSON-RPC, Content-Length
// framing) on each until ctx is cancelled or the listener closes.
func (s *Server) ServeListener(ctx context.Context, ln net.Listener) error {
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go func(c net.Conn) {
			defer c.Close()
			_ = s.Serve(ctx, c, c)
		}(conn)
	}
}

// ServeUnix listens on a Unix domain socket and serves MCP. The socket file is
// removed first if stale and cleaned up on return.
func (s *Server) ServeUnix(ctx context.Context, socketPath string) error {
	_ = os.Remove(socketPath)
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		return err
	}
	defer os.Remove(socketPath)
	return s.ServeListener(ctx, ln)
}
