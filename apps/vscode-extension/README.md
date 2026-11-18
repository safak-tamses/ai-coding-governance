<div align="center">
  <img src="media/hero.png" alt="AIGW — one policy gateway in front of every AI coding agent" width="100%" />
  <h1>AIGW — AI Coding Governance for VS Code</h1>
  <p><b>One policy gateway in front of every AI coding agent.</b><br/>
  Every file edit, shell command, and tool call your AI agents make is checked against your policies, sandboxed, and recorded — live, inside the editor.</p>
</div>

---

## Why this exists

AI coding agents (Claude Code, Copilot, Cursor, Gemini, Cline, Codex…) can edit files and run commands on your behalf. That is powerful — and risky. **AIGW** puts a single governance layer between those agents and your repository:

- 🛡️ **Policy enforcement** — deterministic ALLOW / DENY on every tool call, with feedback the agent can act on.
- 📦 **Sandboxing** — filesystem/process confinement (macOS `sandbox-exec`, Linux Landlock).
- 🧾 **Audit trail** — an append-only log of every decision, minimized by default.
- 🤝 **Agent-agnostic** — the same rules apply no matter which AI tool made the request.

This extension is the **in-editor control surface**: a live dashboard, agent configuration, and a one-click demo — so you never have to leave VS Code.

---

## Install & first run (≈3 minutes)

> **Prerequisite:** the `gateway-agent` binary. Build it once from the monorepo:
> ```bash
> go build -o /usr/local/bin/gateway-agent ./apps/gateway-agent
> ```
> or set **`aigw.gatewayPath`** to wherever your binary lives.

1. **Open your project** in VS Code.
2. Click the **🛡 shield** in the Activity Bar → **AI Governance**.
3. Run **`AIGW: Open Getting Started Walkthrough`** (Command Palette) and follow the 5 steps, **or** just hit **Start Gateway**.

That's it. As your AI agents work, decisions stream into the dashboard and the **Recent Decisions** view.

---

## The dashboard

`AIGW: Open Governance Dashboard` (or click the status-bar shield) opens the live dashboard:

| Area | What it shows |
|------|----------------|
| **Hero status pill** | gateway state (stopped / starting / running / error) |
| **Decisions / Allowed / Blocked** | running counters for this workspace |
| **Live decision stream** | each ALLOW / DENY as it happens, newest first, with the rule that fired |
| **Toolbar** | Start, Stop, Run demo, Configure agents |

---

## Tutorial — see a policy block a bad edit

The extension ships a **field-injection** policy and a one-click demo.

1. Run **`AIGW: Run Policy Demo (field injection → DENY)`**.
2. The extension sends this patch through the gateway:
   ```java
   public class Demo {
     @Autowired           // field injection — blocked by policy
     private Repo r;
   }
   ```
3. AIGW evaluates it with a real Java AST validator and returns **DENY** with feedback:
   > `DECISION: DENY [rule=no-field-injection sev=CRITICAL]  Use constructor injection.`
4. The decision appears in the dashboard stream and the audit log.

Now edit the policy under `.aigw/policies/` (or add your own) and watch behavior change. A compliant version is **allowed**:

```java
public class Demo {
  private final Repo r;
  Demo(Repo r) { this.r = r; }   // constructor injection — allowed
}
```

See [`examples/`](examples/) for ready-to-copy policies and sample code.

---

## Connect your AI agents

Run **`AIGW: Configure AI Agents for this Workspace`**, pick a provider (Claude Code, Copilot, Cursor, Gemini, Cline, Codex, Continue, Aider, OpenHands, Zed), and point that agent's MCP / tool runner at the gateway. One gateway governs them all.

<div align="center"><img src="resources/agents.png" alt="Many AI agents, one governance hub" width="70%" /></div>

---

## Settings

| Setting | Default | Description |
|---------|---------|-------------|
| `aigw.gatewayPath` | `gateway-agent` | Path to the gateway-agent binary (abs path or on PATH). |
| `aigw.policiesDir` | `.aigw/policies` | Directory of compiled `*.json` policies (relative to workspace). |
| `aigw.auditPath` | `.aigw/audit.jsonl` | Audit log the Recent Decisions view tails. |
| `aigw.provider` | `claude-code` | The agent provider id this workspace runs. |
| `aigw.autoStart` | `false` | Auto-start the gateway when a workspace with `.aigw/` opens. |

---

## Commands

- `AIGW: Open Governance Dashboard`
- `AIGW: Start Gateway` / `AIGW: Stop Gateway`
- `AIGW: Run Policy Demo (field injection → DENY)`
- `AIGW: Configure AI Agents for this Workspace`
- `AIGW: Open Getting Started Walkthrough`

---

## How it works

<div align="center"><img src="resources/how-it-works.png" alt="Agent → gateway → allow/deny + audit" width="78%" /></div>

The extension launches the local **gateway-agent**, speaks **MCP** (JSON-RPC over stdio) to it, and **tails the audit JSONL** to render decisions live. The gateway itself does the real work: policy evaluation, sandboxing, and audit — identically whether driven from VS Code, a CLI, or CI.

---

## Development

```bash
npm install
npm run build      # bundle with esbuild → dist/extension.js
npm run compile    # type-check only
# Press F5 in VS Code to launch an Extension Development Host.
```

Apache-2.0. Part of the **AI Coding Governance Platform** monorepo.
