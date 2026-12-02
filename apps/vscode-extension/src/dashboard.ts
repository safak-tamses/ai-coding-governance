import * as vscode from "vscode";
import * as fs from "fs";
import * as path from "path";
import * as https from "https";
import * as http from "http";
import { GatewayController } from "./gateway";
import { AGENT_CATALOG } from "./views";
import { LOCAL_KEY_SECRET, normalizeBaseUrl, testLocalLlm, AuthHeader } from "./sonarGuard";

const AUTH_HEADERS: AuthHeader[] = ["bearer", "api-key", "x-api-key", "none"];

interface PolicySummary {
  file: string;
  id: string;
  decision: string;
  severity: string;
  language: string;
}

interface Integrations {
  sonar: { url: string; token: string; projectKey: string };
}

/** The AIGW control panel: Status, Policies, Integrations, Agents — one place. */
export class Dashboard {
  public static current: Dashboard | undefined;
  private readonly panel: vscode.WebviewPanel;
  private readonly disposables: vscode.Disposable[] = [];

  static show(context: vscode.ExtensionContext, gw: GatewayController, section?: string) {
    if (Dashboard.current) {
      Dashboard.current.panel.reveal(vscode.ViewColumn.Active);
      if (section) {
        void Dashboard.current.panel.webview.postMessage({ type: "nav", section });
      }
      return;
    }
    const panel = vscode.window.createWebviewPanel(
      "aigw.dashboard",
      "AI Governance",
      vscode.ViewColumn.Active,
      {
        enableScripts: true,
        retainContextWhenHidden: true,
        localResourceRoots: [vscode.Uri.joinPath(context.extensionUri, "media")],
      }
    );
    Dashboard.current = new Dashboard(panel, context, gw);
    if (section) {
      setTimeout(() => Dashboard.current?.post({ type: "nav", section }), 120);
    }
  }

  private constructor(
    panel: vscode.WebviewPanel,
    private readonly context: vscode.ExtensionContext,
    private readonly gw: GatewayController
  ) {
    this.panel = panel;
    panel.iconPath = vscode.Uri.joinPath(context.extensionUri, "media", "shield.svg");
    panel.webview.html = this.html(panel.webview);

    this.disposables.push(
      gw.onDecision((e) => this.post({ type: "decision", event: e })),
      gw.onState((s) => this.post({ type: "state", state: s }))
    );

    this.disposables.push(
      panel.webview.onDidReceiveMessage((m) => this.onMessage(m))
    );
    panel.onDidDispose(() => this.dispose(), null, this.disposables);
  }

  private async onMessage(msg: any) {
    switch (msg?.type) {
      case "ready":
        this.post({ type: "state", state: this.gw.state });
        this.post({ type: "seed", events: this.gw.recentDecisions(50) });
        this.post({ type: "agents", agents: AGENT_CATALOG });
        this.sendPolicies();
        this.sendIntegrations();
        break;
      case "start":
        await vscode.commands.executeCommand("aigw.start");
        break;
      case "stop":
        await vscode.commands.executeCommand("aigw.stop");
        break;
      case "demo":
        await vscode.commands.executeCommand("aigw.runDemo");
        break;
      case "configure":
        await vscode.commands.executeCommand("aigw.configureAgents");
        break;
      case "policy:save":
        await this.savePolicy(msg.policy);
        break;
      case "policy:open":
        await this.openFile(msg.file);
        break;
      case "policy:delete":
        await this.deletePolicy(msg.file);
        break;
      case "integrations:save":
        await this.saveIntegrations(msg.integrations);
        break;
      case "sonar:test":
        await this.testSonar();
        break;
      case "guard:save":
        await this.saveGuard(msg.guard);
        break;
      case "guard:bind":
        await vscode.commands.executeCommand("aigw.sonarGuard.bindSonarLint");
        break;
      case "guard:key":
        await vscode.commands.executeCommand("aigw.sonarGuard.setLocalApiKey");
        await this.sendGuard();
        break;
      case "guard:test":
        await this.testGuardLlm(msg.guard);
        break;
    }
  }

  // ---- workspace helpers ----------------------------------------------------

  private root(): string | undefined {
    return vscode.workspace.workspaceFolders?.[0]?.uri.fsPath;
  }

  private policiesDir(): string | undefined {
    const r = this.root();
    if (!r) {
      return undefined;
    }
    return path.join(r, vscode.workspace.getConfiguration("aigw").get("policiesDir", ".aigw/policies"));
  }

  private integrationsPath(): string | undefined {
    const r = this.root();
    return r ? path.join(r, ".aigw", "integrations.json") : undefined;
  }

  // ---- policies -------------------------------------------------------------

  private sendPolicies() {
    const dir = this.policiesDir();
    const out: PolicySummary[] = [];
    if (dir && fs.existsSync(dir)) {
      for (const f of fs.readdirSync(dir)) {
        if (!f.endsWith(".json")) {
          continue;
        }
        try {
          const p = JSON.parse(fs.readFileSync(path.join(dir, f), "utf8"));
          const rule = p?.spec?.rules?.[0] ?? {};
          out.push({
            file: path.join(dir, f),
            id: p?.metadata?.id ?? f,
            decision: rule?.action?.decision ?? "?",
            severity: rule?.severity ?? "?",
            language: p?.spec?.scope?.languages?.[0] ?? "any",
          });
        } catch {
          /* skip invalid */
        }
      }
    }
    this.post({ type: "policies", policies: out, hasWorkspace: !!this.root() });
  }

  private async savePolicy(p: any) {
    const dir = this.policiesDir();
    if (!dir) {
      vscode.window.showErrorMessage("AIGW: open a folder before creating a policy.");
      return;
    }
    const id = String(p.id || "").trim().toLowerCase().replace(/[^a-z0-9-]+/g, "-");
    if (!id) {
      vscode.window.showErrorMessage("AIGW: policy needs a name.");
      return;
    }
    const policy = {
      apiVersion: "aigateway.io/v1",
      kind: "Policy",
      metadata: { id, version: "1.0.0", owner: "workspace" },
      spec: {
        scope: { languages: [p.language || "java"] },
        rules: [
          {
            id,
            trigger: "before_tool_execution",
            operation: p.operation || "workspace.apply_patch",
            severity: p.severity || "CRITICAL",
            validator: { type: "ast", engine: p.language || "java" },
            action: { decision: p.decision || "DENY", feedback: p.feedback || "" },
          },
        ],
      },
    };
    try {
      fs.mkdirSync(dir, { recursive: true });
      fs.writeFileSync(path.join(dir, `${id}.json`), JSON.stringify(policy, null, 2));
      vscode.window.showInformationMessage(`AIGW: saved policy "${id}". Restart the gateway to apply.`);
      this.sendPolicies();
    } catch (e: any) {
      vscode.window.showErrorMessage(`AIGW: could not save policy — ${e.message}`);
    }
  }

  private async openFile(file: string) {
    try {
      const doc = await vscode.workspace.openTextDocument(vscode.Uri.file(file));
      await vscode.window.showTextDocument(doc, vscode.ViewColumn.Beside);
    } catch (e: any) {
      vscode.window.showErrorMessage(`AIGW: cannot open ${file} — ${e.message}`);
    }
  }

  private async deletePolicy(file: string) {
    const ok = await vscode.window.showWarningMessage(
      `Delete policy file ${path.basename(file)}? This cannot be undone.`,
      { modal: true },
      "Delete"
    );
    if (ok !== "Delete") {
      return;
    }
    try {
      fs.unlinkSync(file);
      this.sendPolicies();
    } catch (e: any) {
      vscode.window.showErrorMessage(`AIGW: could not delete — ${e.message}`);
    }
  }

  // ---- integrations (Sonar) -------------------------------------------------

  private readIntegrations(): Integrations {
    const p = this.integrationsPath();
    const empty: Integrations = { sonar: { url: "", token: "", projectKey: "" } };
    if (!p || !fs.existsSync(p)) {
      return empty;
    }
    try {
      const j = JSON.parse(fs.readFileSync(p, "utf8"));
      return { sonar: { url: j?.sonar?.url ?? "", token: j?.sonar?.token ?? "", projectKey: j?.sonar?.projectKey ?? "" } };
    } catch {
      return empty;
    }
  }

  private sendIntegrations() {
    this.post({ type: "integrations", integrations: this.readIntegrations(), hasWorkspace: !!this.root() });
    this.sendGuard();
  }

  private async sendGuard() {
    const c = vscode.workspace.getConfiguration("aigw.sonarGuard");
    const hasKey = !!(await this.context.secrets.get(LOCAL_KEY_SECRET));
    this.post({
      type: "guard",
      guard: {
        enabled: c.get("enabled", true),
        fixer: c.get("fixer", "off"),
        scope: c.get("scope", "changedLines"),
        maxLlmAttempts: c.get("maxLlmAttempts", 1),
        baseUrl: c.get("localLlm.baseUrl", "http://localhost:8000/v1"),
        model: c.get("localLlm.model", "glm-5.3"),
        authHeader: c.get("localLlm.authHeader", "bearer"),
        allowSelfSigned: c.get("localLlm.allowSelfSignedCert", false),
        hasKey,
        copilotFamily: c.get("copilot.modelFamily", ""),
        sonarInstalled: !!vscode.extensions.getExtension("SonarSource.sonarlint-vscode"),
      },
    });
  }

  /** Stores the API key typed in the form (empty field = keep the stored key). */
  private async storeKeyFromForm(g: any) {
    if (g?.clearKey) {
      await this.context.secrets.delete(LOCAL_KEY_SECRET);
      return;
    }
    const key = String(g?.apiKey ?? "").trim();
    if (key) {
      await this.context.secrets.store(LOCAL_KEY_SECRET, key);
    }
  }

  private async saveGuard(g: any) {
    const c = vscode.workspace.getConfiguration("aigw.sonarGuard");
    const target = this.root() ? vscode.ConfigurationTarget.Workspace : vscode.ConfigurationTarget.Global;
    const fixer = ["off", "local", "copilot"].includes(g?.fixer) ? g.fixer : "off";
    const authHeader = AUTH_HEADERS.includes(g?.authHeader) ? g.authHeader : "bearer";
    try {
      await c.update("enabled", !!g?.enabled, target);
      await c.update("fixer", fixer, target);
      await c.update("scope", g?.scope === "file" ? "file" : "changedLines", target);
      await c.update("maxLlmAttempts", Math.max(0, Math.min(2, Number(g?.maxLlmAttempts) || 0)), target);
      await c.update("localLlm.baseUrl", normalizeBaseUrl(g?.baseUrl), target);
      await c.update("localLlm.model", String(g?.model ?? "").trim(), target);
      await c.update("localLlm.authHeader", authHeader, target);
      await c.update("localLlm.allowSelfSignedCert", !!g?.allowSelfSigned, target);
      await c.update("copilot.modelFamily", String(g?.copilotFamily ?? "").trim(), target);
      await this.storeKeyFromForm(g);
      vscode.window.showInformationMessage("AIGW: Sonar Guard settings saved.");
      await this.sendGuard();
    } catch (e: any) {
      vscode.window.showErrorMessage(`AIGW: could not save Sonar Guard settings — ${e.message}`);
    }
  }

  /** Tests the values currently in the form (key: typed one, else the stored one). */
  private async testGuardLlm(g: any) {
    this.post({ type: "guard:test", pending: true, text: "Connecting to the local LLM…" });
    const typed = String(g?.apiKey ?? "").trim();
    const apiKey = typed || (await this.context.secrets.get(LOCAL_KEY_SECRET)) || "";
    const c = vscode.workspace.getConfiguration("aigw.sonarGuard");
    const r = await testLocalLlm({
      baseUrl: normalizeBaseUrl(g?.baseUrl),
      model: String(g?.model ?? "").trim(),
      apiKey,
      authHeader: AUTH_HEADERS.includes(g?.authHeader) ? g.authHeader : "bearer",
      allowSelfSigned: !!g?.allowSelfSigned,
      extraBody: c.get("localLlm.extraBody", {}),
    });
    const keyNote = apiKey ? "" : " (no API key was sent)";
    this.post({ type: "guard:test", ok: r.ok, text: r.text + (r.ok ? "" : keyNote) });
  }

  private async saveIntegrations(cfg: any) {
    const p = this.integrationsPath();
    if (!p) {
      vscode.window.showErrorMessage("AIGW: open a folder before configuring integrations.");
      return;
    }
    const data: Integrations = {
      sonar: {
        url: String(cfg?.sonar?.url ?? "").trim().replace(/\/+$/, ""),
        token: String(cfg?.sonar?.token ?? "").trim(),
        projectKey: String(cfg?.sonar?.projectKey ?? "").trim(),
      },
    };
    try {
      fs.mkdirSync(path.dirname(p), { recursive: true });
      fs.writeFileSync(p, JSON.stringify(data, null, 2));
      // Keep secrets out of version control.
      const gi = path.join(path.dirname(p), ".gitignore");
      if (!fs.existsSync(gi)) {
        fs.writeFileSync(gi, "integrations.json\naudit.jsonl\n");
      }
      vscode.window.showInformationMessage("AIGW: integrations saved to .aigw/integrations.json (gitignored).");
      this.sendIntegrations();
    } catch (e: any) {
      vscode.window.showErrorMessage(`AIGW: could not save integrations — ${e.message}`);
    }
  }

  /** Live SonarQube Quality Gate check (same API the aigw sonar command uses). */
  private async testSonar() {
    const cfg = this.readIntegrations().sonar;
    if (!cfg.url || !cfg.projectKey) {
      this.post({ type: "sonar:result", ok: false, text: "Set the Sonar URL and project key first." });
      return;
    }
    this.post({ type: "sonar:result", pending: true, text: "Contacting SonarQube…" });
    try {
      const { status, failed } = await sonarQualityGate(cfg.url, cfg.token, cfg.projectKey);
      if (status === "OK") {
        this.post({ type: "sonar:result", ok: true, text: `Quality Gate PASS (project ${cfg.projectKey})` });
      } else {
        this.post({
          type: "sonar:result",
          ok: false,
          text: `Quality Gate ${status}: ${failed.join(", ") || "see SonarQube"}`,
        });
      }
    } catch (e: any) {
      this.post({ type: "sonar:result", ok: false, text: `Connection failed: ${e.message}` });
    }
  }

  // ---- webview --------------------------------------------------------------

  private post(msg: unknown) {
    void this.panel.webview.postMessage(msg);
  }

  private html(webview: vscode.Webview): string {
    const nonce = nonceStr();
    const hero = webview.asWebviewUri(vscode.Uri.joinPath(this.context.extensionUri, "media", "hero.png"));
    const csp = [
      `default-src 'none'`,
      `img-src ${webview.cspSource} https: data:`,
      `style-src ${webview.cspSource} 'unsafe-inline'`,
      `script-src 'nonce-${nonce}'`,
    ].join("; ");

    return /* html */ `<!doctype html>
<html lang="en"><head>
<meta charset="utf-8" />
<meta http-equiv="Content-Security-Policy" content="${csp}" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<style>
  :root { --brand:#8b7bff; --radius:12px; }
  * { box-sizing:border-box; }
  body { margin:0; font-family:var(--vscode-font-family); color:var(--vscode-foreground); background:var(--vscode-editor-background); }
  .app { display:grid; grid-template-columns:200px 1fr; min-height:100vh; }
  nav { border-right:1px solid var(--vscode-widget-border,rgba(128,128,128,.25)); padding:18px 10px; }
  nav .brand { display:flex; align-items:center; gap:8px; font-weight:700; padding:0 8px 14px; }
  nav .brand .dot { width:9px; height:9px; border-radius:50%; background:#8a8a8a; }
  nav .brand .dot.running { background:#3fd07f; box-shadow:0 0 8px #3fd07f; }
  nav .brand .dot.error { background:#ff5c5c; }
  nav a { display:block; padding:9px 12px; border-radius:8px; cursor:pointer; font-size:13px; color:var(--vscode-foreground); text-decoration:none; }
  nav a.active { background:var(--vscode-list-activeSelectionBackground); color:var(--vscode-list-activeSelectionForeground); }
  main { padding:0; overflow:auto; }
  section { display:none; padding:22px 26px; }
  section.active { display:block; }
  h1 { font-size:20px; margin:0 0 4px; }
  h2 { font-size:13px; text-transform:uppercase; letter-spacing:.6px; opacity:.7; margin:22px 0 10px; }
  p.sub { opacity:.7; margin:0 0 16px; font-size:13px; }
  .hero { position:relative; border-radius:var(--radius); overflow:hidden; min-height:140px; display:flex; align-items:center; background:linear-gradient(120deg,#1b1140,#3a2a8f); margin-bottom:16px; }
  .hero img { position:absolute; inset:0; width:100%; height:100%; object-fit:cover; opacity:.5; }
  .hero .in { position:relative; padding:20px 24px; }
  .hero h1 { color:#fff; } .hero p { color:#d9d4ff; margin:6px 0 0; max-width:520px; font-size:13px; }
  button { font-family:inherit; font-size:12px; font-weight:600; border:1px solid transparent; border-radius:8px; padding:7px 13px; cursor:pointer; background:var(--vscode-button-background); color:var(--vscode-button-foreground); }
  button.sec { background:var(--vscode-button-secondaryBackground); color:var(--vscode-button-secondaryForeground); }
  button:hover { filter:brightness(1.08); }
  .toolbar { display:flex; gap:8px; flex-wrap:wrap; margin-bottom:8px; }
  .grid { display:grid; grid-template-columns:repeat(3,1fr); gap:12px; margin:8px 0 4px; }
  .card { border:1px solid var(--vscode-widget-border,rgba(128,128,128,.25)); border-radius:var(--radius); padding:14px 16px; background:var(--vscode-editorWidget-background); }
  .card .k { font-size:11px; text-transform:uppercase; letter-spacing:.6px; opacity:.7; }
  .card .v { font-size:26px; font-weight:700; margin-top:4px; }
  .card.deny .v { color:#ff6b6b; } .card.allow .v { color:#3fd07f; }
  .stream { border:1px solid var(--vscode-widget-border,rgba(128,128,128,.25)); border-radius:var(--radius); overflow:hidden; }
  .row { display:flex; align-items:center; gap:10px; padding:10px 14px; border-top:1px solid var(--vscode-widget-border,rgba(128,128,128,.18)); }
  .row:first-child { border-top:none; }
  .row.new { animation:flash 1.2s ease; } @keyframes flash { from{background:rgba(139,123,255,.22);} to{background:transparent;} }
  .badge { font-size:10px; font-weight:700; padding:3px 8px; border-radius:999px; }
  .badge.ALLOW,.ok { background:rgba(63,208,127,.16); color:#3fd07f; }
  .badge.DENY,.bad { background:rgba(255,107,107,.16); color:#ff6b6b; }
  .res { font-family:var(--vscode-editor-font-family); font-size:12px; flex:1; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
  .meta { font-size:11px; opacity:.6; }
  label { display:block; font-size:12px; opacity:.85; margin:12px 0 5px; }
  input, select, textarea { width:100%; font-family:inherit; font-size:13px; padding:8px 10px; border-radius:7px; border:1px solid var(--vscode-input-border,rgba(128,128,128,.4)); background:var(--vscode-input-background); color:var(--vscode-input-foreground); }
  textarea { min-height:60px; resize:vertical; }
  .form { max-width:560px; }
  .two { display:grid; grid-template-columns:1fr 1fr; gap:12px; }
  .list { border:1px solid var(--vscode-widget-border,rgba(128,128,128,.25)); border-radius:var(--radius); overflow:hidden; margin-bottom:16px; }
  .plrow { display:flex; align-items:center; gap:10px; padding:10px 14px; border-top:1px solid var(--vscode-widget-border,rgba(128,128,128,.18)); }
  .plrow:first-child { border-top:none; }
  .plrow .id { font-weight:600; flex:1; }
  .plrow .mini { font-size:11px; opacity:.6; }
  .link { color:var(--brand); cursor:pointer; font-size:12px; }
  .empty { padding:22px; text-align:center; opacity:.6; font-size:13px; }
  .note { font-size:12px; opacity:.7; margin-top:8px; }
  .status { margin-top:10px; font-size:13px; }
</style></head>
<body>
<div class="app">
  <nav>
    <div class="brand"><span id="dot" class="dot"></span> AIGW</div>
    <a data-sec="status" class="active">Status</a>
    <a data-sec="policies">Policies</a>
    <a data-sec="integrations">Integrations</a>
    <a data-sec="agents">AI Agents</a>
  </nav>
  <main>
    <!-- STATUS -->
    <section id="status" class="active">
      <div class="hero"><img src="${hero}" alt="" onerror="this.style.display='none'"/>
        <div class="in"><h1>AI Coding Governance</h1>
        <p>One policy gateway in front of every AI agent. Every edit is checked and recorded — live, below.</p></div>
      </div>
      <div class="toolbar">
        <button id="start">Start gateway</button>
        <button id="stop" class="sec">Stop</button>
        <button id="demo" class="sec">Run policy demo</button>
      </div>
      <div class="grid">
        <div class="card"><div class="k">Decisions</div><div class="v" id="total">0</div></div>
        <div class="card allow"><div class="k">Allowed</div><div class="v" id="allowed">0</div></div>
        <div class="card deny"><div class="k">Blocked</div><div class="v" id="denied">0</div></div>
      </div>
      <h2>Live decision stream</h2>
      <div class="stream" id="stream"><div class="empty" id="empty">Waiting for AI agent activity…</div></div>
    </section>

    <!-- POLICIES -->
    <section id="policies">
      <h1>Policies</h1>
      <p class="sub">Rules the gateway enforces on every tool call. Create one below — no YAML needed. Restart the gateway to apply.</p>
      <div class="list" id="pllist"></div>
      <h2>New / update policy</h2>
      <div class="form">
        <label>Policy name</label>
        <input id="p_id" placeholder="e.g. no-field-injection" />
        <div class="two">
          <div><label>Language</label>
            <select id="p_lang"><option>java</option><option>typescript</option><option>python</option><option>go</option></select></div>
          <div><label>Severity</label>
            <select id="p_sev"><option>CRITICAL</option><option>HIGH</option><option>MEDIUM</option><option>LOW</option></select></div>
        </div>
        <div class="two">
          <div><label>Operation</label>
            <select id="p_op"><option>workspace.apply_patch</option><option>process.exec</option></select></div>
          <div><label>Decision</label>
            <select id="p_dec"><option>DENY</option><option>ALLOW</option></select></div>
        </div>
        <label>Feedback to the agent</label>
        <textarea id="p_fb" placeholder="e.g. Use constructor injection."></textarea>
        <div class="toolbar" style="margin-top:14px"><button id="p_save">Save policy</button></div>
        <p class="note">Saved to <code>.aigw/policies/&lt;name&gt;.json</code>. The same canonical schema the CLI validates.</p>
      </div>
    </section>

    <!-- INTEGRATIONS -->
    <section id="integrations">
      <h1>Integrations</h1>
      <p class="sub">Connect external quality & security systems. These run in the completion/CI quality pipeline (master plan §14).</p>
      <h2>SonarQube — Quality Gate</h2>
      <div class="form">
        <label>Server URL</label>
        <input id="s_url" placeholder="https://sonarqube.mycompany.com" />
        <div class="two">
          <div><label>Project key</label><input id="s_key" placeholder="my-project" /></div>
          <div><label>Token</label><input id="s_token" type="password" placeholder="squ_xxx (stored locally, gitignored)" /></div>
        </div>
        <div class="toolbar" style="margin-top:14px">
          <button id="s_save">Save</button>
          <button id="s_test" class="sec">Test connection</button>
        </div>
        <div class="status" id="s_status"></div>
        <p class="note">Written to <code>.aigw/integrations.json</code> (gitignored). CI uses the same file: <code>aigw sonar test</code>.</p>
      </div>

      <h2>Sonar Guard — AI-generated code</h2>
      <div class="form">
        <p class="note" style="margin-top:0">Copilot (inline, Chat, Agent) or any assistant writes code → SonarQube for IDE analyzes it with your server's Quality Profile → Sonar quick fixes are applied (0 tokens) → optionally a model fixes what is left, <b>once</b>. Rules are never sent to the model.</p>
        <div class="status" id="g_sonar"></div>
        <div class="toolbar" style="margin-top:10px">
          <button id="g_bind" class="sec">Bind SonarQube for IDE to this connection</button>
        </div>
        <div class="two">
          <div><label>Sonar Guard</label>
            <select id="g_enabled"><option value="true">On</option><option value="false">Off</option></select></div>
          <div><label>Scope</label>
            <select id="g_scope"><option value="changedLines">Changed lines only</option><option value="file">Whole file</option></select></div>
        </div>
        <div class="two">
          <div><label>Fixer for remaining findings</label>
            <select id="g_fixer">
              <option value="off">Off — quick fixes only (0 tokens)</option>
              <option value="local">Local LLM (e.g. GLM 5.3)</option>
              <option value="copilot">Copilot model</option>
            </select></div>
          <div><label>Max model rounds</label>
            <select id="g_max"><option value="1">1 (single shot)</option><option value="2">2</option><option value="0">0</option></select></div>
        </div>
        <div id="g_local">
          <div class="two">
            <div><label>Local LLM base URL (OpenAI-compatible)</label><input id="g_url" placeholder="http://llm.mycompany:8000/v1" /></div>
            <div><label>Model</label><input id="g_model" placeholder="glm-5.3" /></div>
          </div>
          <div class="two">
            <div><label>API key <span id="g_keystate" class="mini"></span></label>
              <input id="g_apikey" type="password" autocomplete="off" placeholder="paste key (stored in VS Code secret storage)" /></div>
            <div><label>Auth header</label>
              <select id="g_auth">
                <option value="bearer">Authorization: Bearer &lt;key&gt;</option>
                <option value="api-key">api-key: &lt;key&gt;</option>
                <option value="x-api-key">x-api-key: &lt;key&gt;</option>
                <option value="none">No auth</option>
              </select></div>
          </div>
          <label><input id="g_selfsigned" type="checkbox" style="width:auto;margin-right:6px" />Allow self-signed / internal-CA TLS certificate</label>
          <div class="toolbar" style="margin-top:10px">
            <button id="g_test" class="sec">Test connection</button>
            <button id="g_clearkey" class="sec">Clear stored key</button>
          </div>
          <div class="status" id="g_teststatus"></div>
          <p class="note">Leave the key field empty to keep the stored key. The key is never written to settings or <code>.aigw/</code>.</p>
        </div>
        <div id="g_copilot">
          <label>Copilot model family (optional)</label><input id="g_family" placeholder="empty = first available, e.g. gpt-4.1" />
        </div>
        <div class="toolbar" style="margin-top:14px"><button id="g_save">Save Sonar Guard</button></div>
      </div>
    </section>

    <!-- AGENTS -->
    <section id="agents">
      <h1>AI Agents</h1>
      <p class="sub">One gateway governs them all. Set which agent this workspace runs, then point its MCP / tool runner at the gateway.</p>
      <div class="toolbar"><button id="a_configure">Configure agent for this workspace</button></div>
      <div class="list" id="aglist"></div>
    </section>
  </main>
</div>

<script nonce="${nonce}">
  const vscode = acquireVsCodeApi();
  const $ = (id) => document.getElementById(id);
  let total=0, allowed=0, denied=0;

  // nav
  document.querySelectorAll("nav a").forEach(a => a.onclick = () => {
    document.querySelectorAll("nav a").forEach(x=>x.classList.remove("active"));
    document.querySelectorAll("section").forEach(x=>x.classList.remove("active"));
    a.classList.add("active"); $(a.dataset.sec).classList.add("active");
  });

  function counts(){ $("total").textContent=total; $("allowed").textContent=allowed; $("denied").textContent=denied; }
  function tally(e){ total++; e.decision==="DENY"?denied++:allowed++; }
  function addRow(e,isNew){ const em=$("empty"); if(em)em.remove();
    const r=document.createElement("div"); r.className="row"+(isNew?" new":"");
    const meta=e.decision==="DENY"?(e.rule_id||e.severity||"policy"):(e.provider||"");
    r.innerHTML='<span class="badge '+e.decision+'">'+e.decision+'</span><span class="res">'+(e.resource||e.operation||"")+'</span><span class="meta">'+meta+'</span>';
    const s=$("stream"); s.insertBefore(r,s.firstChild); while(s.children.length>60) s.removeChild(s.lastChild);
  }

  function renderPolicies(list, hasWs){
    const el=$("pllist");
    if(!hasWs){ el.innerHTML='<div class="empty">Open a folder to manage policies.</div>'; return; }
    if(!list.length){ el.innerHTML='<div class="empty">No policies yet. Create one below.</div>'; return; }
    el.innerHTML="";
    for(const p of list){
      const row=document.createElement("div"); row.className="plrow";
      row.innerHTML='<span class="id">'+p.id+'</span>'+
        '<span class="badge '+(p.decision==="DENY"?"DENY":"ALLOW")+'">'+p.decision+'</span>'+
        '<span class="mini">'+p.language+' · '+p.severity+'</span>'+
        '<span class="link" data-open="'+encodeURIComponent(p.file)+'">Edit JSON</span>'+
        '<span class="link bad-link" data-del="'+encodeURIComponent(p.file)+'">Delete</span>';
      el.appendChild(row);
    }
    el.querySelectorAll("[data-open]").forEach(x=>x.onclick=()=>vscode.postMessage({type:"policy:open",file:decodeURIComponent(x.dataset.open)}));
    el.querySelectorAll("[data-del]").forEach(x=>x.onclick=()=>vscode.postMessage({type:"policy:delete",file:decodeURIComponent(x.dataset.del)}));
  }

  function renderAgents(list){
    const el=$("aglist"); el.innerHTML="";
    for(const a of list){
      const row=document.createElement("div"); row.className="plrow";
      row.innerHTML='<span class="id">'+a.label+'</span><span class="mini">'+a.id+' · '+a.enforcement+'</span>';
      el.appendChild(row);
    }
  }

  window.addEventListener("message",(ev)=>{
    const m=ev.data;
    if(m.type==="nav"){ const a=document.querySelector('nav a[data-sec="'+m.section+'"]'); if(a) a.click(); }
    else if(m.type==="state"){ $("dot").className="dot "+(m.state==="running"?"running":m.state==="error"?"error":""); }
    else if(m.type==="seed"){ for(const e of m.events.slice().reverse()){tally(e);addRow(e,false);} counts(); }
    else if(m.type==="decision"){ tally(m.event); addRow(m.event,true); counts(); }
    else if(m.type==="policies"){ renderPolicies(m.policies,m.hasWorkspace); }
    else if(m.type==="agents"){ renderAgents(m.agents); }
    else if(m.type==="integrations"){ const s=m.integrations.sonar; $("s_url").value=s.url; $("s_key").value=s.projectKey; $("s_token").value=s.token; }
    else if(m.type==="guard"){ const g=m.guard;
      $("g_enabled").value=String(g.enabled); $("g_scope").value=g.scope; $("g_fixer").value=g.fixer; $("g_max").value=String(g.maxLlmAttempts);
      $("g_url").value=g.baseUrl; $("g_model").value=g.model; $("g_family").value=g.copilotFamily; fixerVis();
      $("g_auth").value=g.authHeader; $("g_selfsigned").checked=!!g.allowSelfSigned; $("g_apikey").value="";
      $("g_keystate").innerHTML=g.hasKey?'<span class="ok badge">key stored</span>':'<span class="bad badge">no key stored</span>';
      $("g_sonar").innerHTML=g.sonarInstalled?'<span class="ok badge">SonarQube for IDE installed</span>':'<span class="bad badge">SonarQube for IDE not installed — required for analysis</span>'; }
    else if(m.type==="guard:test"){ $("g_teststatus").innerHTML='<span class="'+(m.pending?"":(m.ok?"ok badge":"bad badge"))+'">'+esc(m.text)+'</span>'; }
    else if(m.type==="sonar:result"){ const el=$("s_status"); el.innerHTML='<span class="'+(m.pending?"":(m.ok?"ok badge":"bad badge"))+'">'+m.text+'</span>'; }
  });

  $("start").onclick=()=>vscode.postMessage({type:"start"});
  $("stop").onclick=()=>vscode.postMessage({type:"stop"});
  $("demo").onclick=()=>vscode.postMessage({type:"demo"});
  $("a_configure").onclick=()=>vscode.postMessage({type:"configure"});
  $("p_save").onclick=()=>vscode.postMessage({type:"policy:save",policy:{
    id:$("p_id").value, language:$("p_lang").value, severity:$("p_sev").value,
    operation:$("p_op").value, decision:$("p_dec").value, feedback:$("p_fb").value }});
  $("s_save").onclick=()=>vscode.postMessage({type:"integrations:save",integrations:{sonar:{
    url:$("s_url").value, projectKey:$("s_key").value, token:$("s_token").value }}});
  $("s_test").onclick=()=>vscode.postMessage({type:"sonar:test"});
  function fixerVis(){ const f=$("g_fixer").value; $("g_local").style.display=f==="local"?"block":"none"; $("g_copilot").style.display=f==="copilot"?"block":"none"; }
  $("g_fixer").onchange=fixerVis;
  $("g_bind").onclick=()=>vscode.postMessage({type:"guard:bind"});
  function esc(s){ return String(s).replace(/[&<>"']/g,(ch)=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[ch])); }
  function guardForm(extra){ return Object.assign({
    enabled:$("g_enabled").value==="true", scope:$("g_scope").value, fixer:$("g_fixer").value,
    maxLlmAttempts:Number($("g_max").value), baseUrl:$("g_url").value, model:$("g_model").value,
    apiKey:$("g_apikey").value, authHeader:$("g_auth").value, allowSelfSigned:$("g_selfsigned").checked,
    copilotFamily:$("g_family").value }, extra||{}); }
  $("g_test").onclick=()=>vscode.postMessage({type:"guard:test",guard:guardForm()});
  $("g_clearkey").onclick=()=>vscode.postMessage({type:"guard:save",guard:guardForm({apiKey:"",clearKey:true})});
  $("g_save").onclick=()=>vscode.postMessage({type:"guard:save",guard:guardForm()});

  vscode.postMessage({type:"ready"});
</script>
</body></html>`;
  }

  dispose() {
    Dashboard.current = undefined;
    this.panel.dispose();
    for (const d of this.disposables) {
      d.dispose();
    }
  }
}

/** Minimal SonarQube Quality Gate call (token as basic-auth username). */
function sonarQualityGate(
  baseUrl: string,
  token: string,
  projectKey: string
): Promise<{ status: string; failed: string[] }> {
  return new Promise((resolve, reject) => {
    let u: URL;
    try {
      u = new URL(`${baseUrl}/api/qualitygates/project_status?projectKey=${encodeURIComponent(projectKey)}`);
    } catch {
      reject(new Error("invalid URL"));
      return;
    }
    const lib = u.protocol === "http:" ? http : https;
    const headers: Record<string, string> = {};
    if (token) {
      headers["Authorization"] = "Basic " + Buffer.from(`${token}:`).toString("base64");
    }
    const req = lib.request(u, { method: "GET", headers, timeout: 15000 }, (res) => {
      let body = "";
      res.on("data", (d) => (body += d));
      res.on("end", () => {
        if (res.statusCode !== 200) {
          reject(new Error(`HTTP ${res.statusCode}`));
          return;
        }
        try {
          const j = JSON.parse(body);
          const ps = j.projectStatus ?? {};
          const failed = (ps.conditions ?? [])
            .filter((c: any) => c.status !== "OK")
            .map((c: any) => `${c.metricKey}=${c.actualValue}`);
          resolve({ status: ps.status ?? "UNKNOWN", failed });
        } catch (e: any) {
          reject(new Error("bad response"));
        }
      });
    });
    req.on("timeout", () => req.destroy(new Error("timeout")));
    req.on("error", (e) => reject(e));
    req.end();
  });
}

function nonceStr(): string {
  let s = "";
  const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789";
  for (let i = 0; i < 32; i++) {
    s += chars.charAt(Math.floor(Math.random() * chars.length));
  }
  return s;
}
