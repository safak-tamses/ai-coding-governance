// Command gateway-agent is the Local Governance Runtime daemon (master plan
// §7). It builds the data-plane runtime (policy engine + brokers + identity +
// audit) and serves the canonical tool set to an agent over MCP (JSON-RPC 2.0
// on stdio). All logs go to stderr so stdout stays a clean MCP channel.
//
// Usage:
//
//	gateway-agent serve --workspace ./repo --policies ./policy-packs/compiled \
//	    --profiles ./policy-packs/enterprise-defaults/command-profiles.json \
//	    --audit ./.aigw/audit.jsonl --repo payment-service --provider claude-code
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	aigwexecution "github.com/ai-coding-governance/aigw/crates/aigw-execution"
	aigwidentity "github.com/ai-coding-governance/aigw/crates/aigw-identity"
	aigwmcp "github.com/ai-coding-governance/aigw/crates/aigw-mcp"
	aigwsandbox "github.com/ai-coding-governance/aigw/crates/aigw-sandbox"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	fs := flag.NewFlagSet("gateway-agent", flag.ExitOnError)
	workspace := fs.String("workspace", ".", "workspace root")
	policies := fs.String("policies", "", "directory of compiled *.json policies")
	profiles := fs.String("profiles", "", "command-profiles JSON file")
	audit := fs.String("audit", "", "audit JSONL path (default <workspace>/.aigw/audit.jsonl)")
	repo := fs.String("repo", "workspace", "repository id")
	provider := fs.String("provider", "unknown", "agent provider id")
	socket := fs.String("socket", "", "serve MCP on this Unix socket instead of stdio")
	noLandlock := fs.Bool("no-landlock", false, "disable Linux Landlock self-confinement (on by default where available)")
	// allow a leading "serve" subcommand
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "serve" {
		args = args[1:]
	}
	_ = fs.Parse(args)

	auditPath := *audit
	if auditPath == "" {
		auditPath = filepath.Join(*workspace, ".aigw", "audit.jsonl")
	}
	if err := os.MkdirAll(filepath.Dir(auditPath), 0o755); err != nil {
		log.Error("cannot create audit dir", "err", err)
		os.Exit(1)
	}

	cap := aigwsandbox.Detect()
	log.Info("sandbox capability", "os", cap.OS, "max_level", cap.MaxLevel, "mechanism", cap.Mechanism)

	// Self-confine the gateway's own filesystem access with Landlock by default
	// where available (Linux ≥ 5.13; no-op elsewhere). Writes are limited to the
	// workspace and audit dir; policies are read-only.
	if !*noLandlock && aigwsandbox.LandlockAvailable() {
		writable := []string{*workspace, filepath.Dir(auditPath)}
		if *socket != "" {
			writable = append(writable, filepath.Dir(*socket)) // allow creating the Unix socket
		}
		var readable []string
		if *policies != "" {
			readable = append(readable, *policies)
		}
		if err := aigwsandbox.RestrictFilesystem(writable, readable); err != nil {
			log.Warn("landlock restriction not applied", "err", err)
		} else {
			log.Info("landlock filesystem restriction active", "writable", writable, "readable", readable)
		}
	}

	router, err := aigwexecution.Build(aigwexecution.Config{
		WorkspaceRoot: *workspace,
		RepositoryID:  *repo,
		PolicyDir:     *policies,
		ProfilesFile:  *profiles,
		AuditPath:     auditPath,
		Device:        aigwidentity.Device{DeviceID: "local-dev", OrganizationID: "local", Subject: localSubject()},
		Provider:      *provider,
		AgentVersion:  "unverified",
		SessionID:     "local-session",
	})
	if err != nil {
		log.Error("failed to build runtime", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	log.Info("Local Governance Runtime ready — serving MCP on stdio",
		"workspace", router.FS.Root(), "provider", *provider, "policies", *policies)

	srv := aigwmcp.NewServer(router)
	if *socket != "" {
		log.Info("serving MCP on Unix socket", "socket", *socket)
		if err := srv.ServeUnix(ctx, *socket); err != nil && ctx.Err() == nil {
			log.Error("mcp socket server error", "err", err)
			os.Exit(1)
		}
	} else if err := srv.Serve(ctx, os.Stdin, os.Stdout); err != nil && ctx.Err() == nil {
		log.Error("mcp server error", "err", err)
		os.Exit(1)
	}
	log.Info("shutdown complete (fail-closed: controlled execution blocked)")
}

func localSubject() string {
	if u := os.Getenv("USER"); u != "" {
		return u
	}
	return "local-user"
}
