import * as vscode from "vscode";
import { GatewayController } from "./gateway";
import { AuditEvent } from "./types";

/** Modern webview dashboard: live governance status + decision stream. */
export class Dashboard {
  public static current: Dashboard | undefined;
  private readonly panel: vscode.WebviewPanel;
  private readonly disposables: vscode.Disposable[] = [];

  static show(context: vscode.ExtensionContext, gw: GatewayController) {
    if (Dashboard.current) {
      Dashboard.current.panel.reveal(vscode.ViewColumn.Active);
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
  }

  private constructor(
    panel: vscode.WebviewPanel,
    context: vscode.ExtensionContext,
    private readonly gw: GatewayController
  ) {
    this.panel = panel;
    panel.iconPath = vscode.Uri.joinPath(context.extensionUri, "media", "shield.svg");
    panel.webview.html = this.html(context, panel.webview);

    // Stream live decisions + state to the webview.
    this.disposables.push(
      gw.onDecision((e) => this.post({ type: "decision", event: e })),
      gw.onState((s) => this.post({ type: "state", state: s }))
    );

    // Handle actions from the webview.
    this.disposables.push(
      panel.webview.onDidReceiveMessage(async (msg) => {
        switch (msg?.type) {
          case "ready":
            this.post({ type: "state", state: gw.state });
            this.post({ type: "seed", events: gw.recentDecisions(50) });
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
        }
      })
    );

    panel.onDidDispose(() => this.dispose(), null, this.disposables);
  }

  private post(msg: unknown) {
    void this.panel.webview.postMessage(msg);
  }

  private uri(context: vscode.ExtensionContext, webview: vscode.Webview, ...p: string[]) {
    return webview.asWebviewUri(vscode.Uri.joinPath(context.extensionUri, ...p));
  }

  private html(context: vscode.ExtensionContext, webview: vscode.Webview): string {
    const nonce = nonceStr();
    const hero = this.uri(context, webview, "media", "hero.png");
    const csp = [
      `default-src 'none'`,
      `img-src ${webview.cspSource} https: data:`,
      `style-src ${webview.cspSource} 'unsafe-inline'`,
      `script-src 'nonce-${nonce}'`,
    ].join("; ");

    return /* html */ `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta http-equiv="Content-Security-Policy" content="${csp}" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<style>
  :root {
    --brand: #8b7bff;
    --brand-2: #5b47e0;
    --radius: 14px;
  }
  * { box-sizing: border-box; }
  body {
    margin: 0;
    font-family: var(--vscode-font-family);
    color: var(--vscode-foreground);
    background: var(--vscode-editor-background);
  }
  .hero {
    position: relative;
    border-radius: var(--radius);
    overflow: hidden;
    margin: 18px 18px 8px;
    min-height: 168px;
    display: flex;
    align-items: center;
    background: linear-gradient(120deg, #1b1140 0%, #2b1d6b 55%, #3a2a8f 100%);
  }
  .hero img {
    position: absolute; inset: 0; width: 100%; height: 100%;
    object-fit: cover; opacity: 0.55;
  }
  .hero .inner { position: relative; padding: 24px 28px; }
  .hero h1 { margin: 0; font-size: 22px; letter-spacing: .2px; color: #fff; }
  .hero p { margin: 8px 0 0; max-width: 540px; color: #d9d4ff; font-size: 13px; }
  .pill {
    display: inline-flex; align-items: center; gap: 6px;
    font-size: 11px; font-weight: 600; text-transform: uppercase;
    letter-spacing: .6px; padding: 4px 10px; border-radius: 999px;
    background: rgba(255,255,255,.14); color: #fff; margin-bottom: 10px;
  }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: #8a8a8a; }
  .dot.running { background: #3fd07f; box-shadow: 0 0 8px #3fd07f; }
  .dot.error { background: #ff5c5c; }
  .toolbar { display: flex; gap: 8px; padding: 8px 18px 2px; flex-wrap: wrap; }
  button {
    font-family: inherit; font-size: 12px; font-weight: 600;
    border: 1px solid var(--vscode-button-border, transparent);
    border-radius: 8px; padding: 7px 14px; cursor: pointer;
    background: var(--vscode-button-background);
    color: var(--vscode-button-foreground);
  }
  button.secondary {
    background: var(--vscode-button-secondaryBackground);
    color: var(--vscode-button-secondaryForeground);
  }
  button:hover { filter: brightness(1.08); }
  .grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; padding: 14px 18px; }
  .card {
    border: 1px solid var(--vscode-widget-border, rgba(128,128,128,.25));
    border-radius: var(--radius); padding: 16px 18px;
    background: var(--vscode-editorWidget-background);
  }
  .card .k { font-size: 11px; text-transform: uppercase; letter-spacing: .6px; opacity: .7; }
  .card .v { font-size: 30px; font-weight: 700; margin-top: 6px; }
  .card.deny .v { color: #ff6b6b; }
  .card.allow .v { color: #3fd07f; }
  .section { padding: 0 18px 24px; }
  .section h2 { font-size: 13px; text-transform: uppercase; letter-spacing: .6px; opacity: .7; }
  .stream { border: 1px solid var(--vscode-widget-border, rgba(128,128,128,.25)); border-radius: var(--radius); overflow: hidden; }
  .row { display: flex; align-items: center; gap: 12px; padding: 11px 14px; border-top: 1px solid var(--vscode-widget-border, rgba(128,128,128,.18)); }
  .row:first-child { border-top: none; }
  .row.new { animation: flash 1.2s ease; }
  @keyframes flash { from { background: rgba(139,123,255,.22); } to { background: transparent; } }
  .badge { font-size: 10px; font-weight: 700; letter-spacing: .5px; padding: 3px 9px; border-radius: 999px; }
  .badge.ALLOW { background: rgba(63,208,127,.16); color: #3fd07f; }
  .badge.DENY { background: rgba(255,107,107,.16); color: #ff6b6b; }
  .row .res { font-family: var(--vscode-editor-font-family); font-size: 12px; flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .row .meta { font-size: 11px; opacity: .6; }
  .empty { padding: 26px; text-align: center; opacity: .6; font-size: 13px; }
</style>
</head>
<body>
  <div class="hero">
    <img src="${hero}" alt="" onerror="this.style.display='none'" />
    <div class="inner">
      <span class="pill"><span id="dot" class="dot"></span><span id="state">stopped</span></span>
      <h1>AI Coding Governance</h1>
      <p>One policy gateway in front of every AI coding agent. Every edit, command, and tool call is checked and recorded — live, below.</p>
    </div>
  </div>

  <div class="toolbar">
    <button id="start">Start gateway</button>
    <button id="stop" class="secondary">Stop</button>
    <button id="demo" class="secondary">Run policy demo</button>
    <button id="configure" class="secondary">Configure agents</button>
  </div>

  <div class="grid">
    <div class="card"><div class="k">Decisions</div><div class="v" id="total">0</div></div>
    <div class="card allow"><div class="k">Allowed</div><div class="v" id="allowed">0</div></div>
    <div class="card deny"><div class="k">Blocked</div><div class="v" id="denied">0</div></div>
  </div>

  <div class="section">
    <h2>Live decision stream</h2>
    <div class="stream" id="stream"><div class="empty" id="empty">Waiting for AI agent activity…</div></div>
  </div>

<script nonce="${nonce}">
  const vscode = acquireVsCodeApi();
  const $ = (id) => document.getElementById(id);
  let total = 0, allowed = 0, denied = 0;

  function counts() {
    $("total").textContent = total;
    $("allowed").textContent = allowed;
    $("denied").textContent = denied;
  }

  function addRow(e, isNew) {
    const empty = $("empty"); if (empty) empty.remove();
    const row = document.createElement("div");
    row.className = "row" + (isNew ? " new" : "");
    const badge = '<span class="badge ' + e.decision + '">' + e.decision + '</span>';
    const meta = e.decision === "DENY"
      ? (e.rule_id || e.severity || "policy")
      : (e.provider || "");
    row.innerHTML = badge +
      '<span class="res">' + (e.resource || e.operation || "") + '</span>' +
      '<span class="meta">' + meta + '</span>';
    const stream = $("stream");
    stream.insertBefore(row, stream.firstChild);
    while (stream.children.length > 60) stream.removeChild(stream.lastChild);
  }

  function tally(e) {
    total++; e.decision === "DENY" ? denied++ : allowed++;
  }

  window.addEventListener("message", (ev) => {
    const m = ev.data;
    if (m.type === "state") {
      $("state").textContent = m.state;
      $("dot").className = "dot " + (m.state === "running" ? "running" : m.state === "error" ? "error" : "");
    } else if (m.type === "seed") {
      for (const e of m.events.slice().reverse()) { tally(e); addRow(e, false); }
      counts();
    } else if (m.type === "decision") {
      tally(m.event); addRow(m.event, true); counts();
    }
  });

  $("start").onclick = () => vscode.postMessage({ type: "start" });
  $("stop").onclick = () => vscode.postMessage({ type: "stop" });
  $("demo").onclick = () => vscode.postMessage({ type: "demo" });
  $("configure").onclick = () => vscode.postMessage({ type: "configure" });

  vscode.postMessage({ type: "ready" });
</script>
</body>
</html>`;
  }

  dispose() {
    Dashboard.current = undefined;
    this.panel.dispose();
    for (const d of this.disposables) {
      d.dispose();
    }
  }
}

function nonceStr(): string {
  let s = "";
  const chars = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789";
  for (let i = 0; i < 32; i++) {
    s += chars.charAt(Math.floor(Math.random() * chars.length));
  }
  return s;
}
