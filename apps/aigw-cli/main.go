// Command aigw is the management binary for the Local Governance Runtime
// (master plan §7.3). It is wired to real runtime components: the adapter
// registry, the policy loader/validator, the sandbox capability probe and the
// local audit store.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"time"

	registry "github.com/ai-coding-governance/aigw/adapters/registry"
	aigwacf "github.com/ai-coding-governance/aigw/crates/aigw-agent-acf"
	aigwaudit "github.com/ai-coding-governance/aigw/crates/aigw-audit"
	aigwcore "github.com/ai-coding-governance/aigw/crates/aigw-core"
	aigwexecution "github.com/ai-coding-governance/aigw/crates/aigw-execution"
	aigwpolicy "github.com/ai-coding-governance/aigw/crates/aigw-policy"
	aigwsandbox "github.com/ai-coding-governance/aigw/crates/aigw-sandbox"
	aigwsonar "github.com/ai-coding-governance/aigw/plugins/sonar"
)

const version = "0.1.0"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	args := os.Args[2:]
	switch os.Args[1] {
	case "doctor":
		doctor()
	case "agents":
		agents(args)
	case "policy":
		policy(args)
	case "audit":
		audit(args)
	case "run":
		run(args)
	case "ci":
		ci(args)
	case "sonar":
		sonarCmd(args)
	case "sandbox":
		if len(args) == 1 && args[0] == "status" {
			printJSON(aigwsandbox.Detect())
		} else {
			fail("usage: aigw sandbox status")
		}
	case "install", "start", "stop", "status", "enroll":
		fmt.Printf("aigw %s: lifecycle managed by the OS service wrapper (deployment/). See docs/operations.\n", os.Args[1])
	case "version", "-v", "--version":
		fmt.Println("aigw", version)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "aigw: unknown command %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func agents(args []string) {
	if len(args) == 0 {
		fail("usage: aigw agents <list|detect|configure>")
	}
	ctx := context.Background()
	switch args[0] {
	case "list":
		fmt.Printf("%-14s %-6s %s\n", "ADAPTER", "LEVEL", "COVERAGE(file_write)")
		for _, a := range registry.All() {
			m := a.Capabilities()
			fmt.Printf("%-14s %-6s %s\n", a.ID(), string(m.EnforcementLevel), string(m.Coverage["file_write"]))
		}
	case "detect":
		for _, a := range registry.All() {
			inst, err := a.Detect(ctx)
			status := "not-detected"
			if err == nil && inst.Detected {
				status = "detected"
				if inst.ExecutablePath != "" {
					status += " (" + inst.ExecutablePath + ")"
				}
			} else if err != nil && err != aigwcore.ErrNotImplemented {
				status = "error: " + err.Error()
			}
			fmt.Printf("%-14s %s\n", a.ID(), status)
		}
	case "configure":
		fs := flag.NewFlagSet("agents configure", flag.ExitOnError)
		provider := fs.String("provider", "", "adapter id")
		workspace := fs.String("workspace", ".", "workspace root")
		_ = fs.Parse(args[1:])
		if *provider == "" {
			fail("usage: aigw agents configure --provider <id> [--workspace <path>]")
		}
		a, ok := registry.Find(*provider)
		if !ok {
			fail("unknown provider: " + *provider)
		}
		inst, err := a.InstallGateway(ctx, aigwacf.GatewayConfig{WorkspaceRoot: *workspace, ManagedConfig: true})
		if err != nil {
			fail("install: " + err.Error())
		}
		fmt.Printf("install: changed=%v backup=%q\n", inst.Changed, inst.BackupPath)
		for _, n := range inst.Notes {
			fmt.Println("  -", n)
		}
		enf, err := a.RestrictNativeTools(ctx, aigwacf.EnforcementConfig{DisableNativeWrite: true, DisableNativeShell: true})
		if err != nil {
			fail("restrict: " + err.Error())
		}
		fmt.Printf("restrict: applied=%v level=%s\n", enf.Applied, enf.AchievedLevel)
		for _, n := range enf.Notes {
			fmt.Println("  -", n)
		}
	default:
		fail("aigw agents: unknown subcommand " + args[0])
	}
}

func policy(args []string) {
	if len(args) == 0 {
		fail("usage: aigw policy <validate|test|status|explain>")
	}
	switch args[0] {
	case "validate", "test":
		fs := flag.NewFlagSet("policy", flag.ExitOnError)
		file := fs.String("file", "", "compiled policy JSON")
		_ = fs.Parse(args[1:])
		if *file == "" {
			fail("usage: aigw policy " + args[0] + " --file <policy.json>")
		}
		data, err := os.ReadFile(*file)
		if err != nil {
			fail(err.Error())
		}
		p, err := aigwpolicy.LoadPolicy(data)
		if err != nil {
			fmt.Printf("INVALID: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("OK: policy %s@%s, %d rule(s)\n", p.Metadata.ID, p.Metadata.Version, len(p.Spec.Rules))
	case "status":
		fmt.Println("active policy bundle: (none loaded in CLI context); the daemon loads --policies at serve time")
	case "explain":
		fs := flag.NewFlagSet("policy explain", flag.ExitOnError)
		rule := fs.String("rule", "", "rule id")
		_ = fs.Parse(args[1:])
		if *rule == "" {
			fail("usage: aigw policy explain --rule <id>")
		}
		fmt.Printf("rule %q: see docs/policies/README.md for the validator/action mapping.\n", *rule)
	default:
		fail("aigw policy: unknown subcommand " + args[0])
	}
}

func audit(args []string) {
	if len(args) == 0 {
		fail("usage: aigw audit <list|violations|export> [--file path]")
	}
	fs := flag.NewFlagSet("audit", flag.ExitOnError)
	file := fs.String("file", filepath.Join(".aigw", "audit.jsonl"), "audit JSONL path")
	format := fs.String("format", "jsonl", "export format: jsonl|cef")
	olderThan := fs.Duration("older-than", 720*time.Hour, "prune events older than this")
	_ = fs.Parse(args[1:])
	events, err := aigwaudit.Read(*file)
	if err != nil {
		fail(err.Error())
	}
	switch args[0] {
	case "list":
		for _, e := range events {
			fmt.Printf("%s  %-22s %-18s %-8s %s\n", e.Timestamp.Format("15:04:05"), e.Operation, e.Resource, e.Decision, e.RuleID)
		}
		fmt.Printf("(%d events in %s)\n", len(events), *file)
	case "violations":
		a := aigwaudit.Summarize(events)
		fmt.Printf("violations=%d total=%d\n", a.Violations, a.Total)
		printJSON(a)
	case "export":
		switch *format {
		case "jsonl":
			enc := json.NewEncoder(os.Stdout)
			for _, e := range events {
				_ = enc.Encode(e)
			}
		case "cef":
			if err := aigwaudit.ExportCEF(events, os.Stdout); err != nil {
				fail(err.Error())
			}
		default:
			fail("unsupported format: " + *format + " (jsonl|cef)")
		}
	case "prune":
		kept, err := aigwaudit.Prune(*file, timeNow().Add(-*olderThan))
		if err != nil {
			fail(err.Error())
		}
		fmt.Printf("retention: kept %d events in %s (pruned older than %s)\n", kept, *file, olderThan.String())
	default:
		fail("aigw audit: unknown subcommand " + args[0])
	}
}

func timeNow() time.Time { return time.Now() }

func run(args []string) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	workspace := fs.String("workspace", ".", "workspace root")
	policies := fs.String("policies", "", "compiled policies dir")
	profiles := fs.String("profiles", "", "command-profiles JSON")
	provider := fs.String("agent", "unknown", "agent provider id")
	_ = fs.Parse(args)
	bin, err := exec.LookPath("gateway-agent")
	if err != nil {
		fmt.Println("gateway-agent not on PATH; build it with: go build -o gateway-agent ./apps/gateway-agent")
		return
	}
	cargs := []string{"serve", "--workspace", *workspace, "--provider", *provider}
	if *policies != "" {
		cargs = append(cargs, "--policies", *policies)
	}
	if *profiles != "" {
		cargs = append(cargs, "--profiles", *profiles)
	}
	cmd := exec.Command(bin, cargs...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	_ = cmd.Run()
}

// ci is the reusable policy gate for local pre-commit and CI/PR validation
// (master plan §14.5). It evaluates the given (or git-changed) files against the
// compiled policies and exits non-zero on any violation.
func ci(args []string) {
	fs := flag.NewFlagSet("ci", flag.ExitOnError)
	policies := fs.String("policies", "policy-packs/compiled", "compiled policies dir")
	workspace := fs.String("workspace", ".", "workspace root")
	base := fs.String("base", "", "git base ref: gate files changed in <base>...HEAD")
	_ = fs.Parse(args)

	files := fs.Args()
	if len(files) == 0 && *base != "" {
		files = gitChangedFiles(*workspace, *base)
	}
	if len(files) == 0 {
		fmt.Println("aigw ci: no files to gate (pass files or --base <ref>)")
		return
	}
	engine, err := aigwexecution.BuildEngine(*policies)
	if err != nil {
		fail("ci: " + err.Error())
	}
	viols, err := aigwexecution.RunGate(context.Background(), engine, *workspace, files)
	if err != nil {
		fail("ci: " + err.Error())
	}
	if len(viols) == 0 {
		fmt.Printf("aigw ci: PASS — %d file(s) gated, no violations\n", len(files))
		return
	}
	fmt.Printf("aigw ci: FAIL — %d violation(s)\n", len(viols))
	for _, v := range viols {
		fmt.Printf("  %-8s %-20s %s: %s\n", v.Decision, v.RuleID, v.File, v.Feedback)
	}
	os.Exit(1)
}

func gitChangedFiles(workspace, base string) []string {
	cmd := exec.Command("git", "diff", "--name-only", base+"...HEAD")
	cmd.Dir = workspace
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var files []string
	for _, line := range splitLines(string(out)) {
		if line != "" {
			files = append(files, line)
		}
	}
	return files
}

func splitLines(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == '\n' {
			out = append(out, cur)
			cur = ""
		} else {
			cur += string(r)
		}
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}

func doctor() {
	fmt.Println("aigw doctor —", version)
	cap := aigwsandbox.Detect()
	fmt.Printf("  sandbox        : %s (max %s) — %s\n", cap.OS, cap.MaxLevel, cap.Mechanism)
	adapters := registry.All()
	ids := make([]string, 0, len(adapters))
	for _, a := range adapters {
		ids = append(ids, a.ID())
	}
	sort.Strings(ids)
	fmt.Printf("  adapters       : %d registered\n", len(ids))
	if _, err := os.Stat(".aigw/audit.jsonl"); err == nil {
		fmt.Println("  audit          : present (.aigw/audit.jsonl)")
	} else {
		fmt.Println("  audit          : none yet")
	}
	fmt.Println("OK")
}

// integrationsFile is the per-workspace integration config the Policy/Integrations
// UI writes. Secrets (tokens) stay local; this file is gitignored by convention.
type integrationsFile struct {
	Sonar struct {
		URL        string `json:"url"`
		Token      string `json:"token"`
		ProjectKey string `json:"projectKey"`
	} `json:"sonar"`
}

// sonarCmd runs the SonarQube Quality Gate for the workspace using the config in
// .aigw/integrations.json (master plan §14.3). Exit 0 = gate OK, 1 = fail/error.
func sonarCmd(args []string) {
	if len(args) == 0 || args[0] != "test" {
		fail("usage: aigw sonar test [--workspace <p>]")
	}
	fs := flag.NewFlagSet("sonar", flag.ExitOnError)
	ws := fs.String("workspace", ".", "workspace root containing .aigw/integrations.json")
	_ = fs.Parse(args[1:])

	path := filepath.Join(*ws, ".aigw", "integrations.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		fail("sonar: cannot read " + path + " — configure Sonar first (AIGW: Configure Integrations)")
	}
	var cfg integrationsFile
	if err := json.Unmarshal(raw, &cfg); err != nil {
		fail("sonar: invalid integrations.json: " + err.Error())
	}
	if cfg.Sonar.URL == "" || cfg.Sonar.ProjectKey == "" {
		fail("sonar: url and projectKey are required in .aigw/integrations.json")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client := aigwsonar.NewClient(cfg.Sonar.URL, cfg.Sonar.Token)
	status, failed, err := client.QualityGate(ctx, cfg.Sonar.ProjectKey)
	if err != nil {
		fmt.Fprintf(os.Stderr, "aigw sonar: connection failed — %v\n", err)
		os.Exit(1)
	}
	if status == "OK" {
		fmt.Printf("aigw sonar: Quality Gate PASS (project %s)\n", cfg.Sonar.ProjectKey)
		return
	}
	fmt.Printf("aigw sonar: Quality Gate %s (project %s)\n", status, cfg.Sonar.ProjectKey)
	for _, f := range failed {
		fmt.Printf("  - %s\n", f)
	}
	os.Exit(1)
}

func printJSON(v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(2)
}

func usage() {
	fmt.Fprint(os.Stderr, `aigw `+version+` — AI Coding Governance Platform CLI

USAGE:
  aigw <command> [flags]

  doctor                                   runtime health + sandbox capability
  agents list | detect                     adapter catalog / detection
  agents configure --provider <id>         install MCP + restrict native tools
  policy validate --file <policy.json>     validate a compiled policy
  policy test --file <policy.json>         load + summarize a policy
  policy explain --rule <id>               explain a rule
  audit list | violations | export         read local audit (--file)
  run --workspace <p> [--policies <d>]     launch gateway-agent (MCP on stdio)
  sonar test [--workspace <p>]             run SonarQube Quality Gate from .aigw/integrations.json
  sandbox status                           OS sandbox capability
  version | help
`)
}
