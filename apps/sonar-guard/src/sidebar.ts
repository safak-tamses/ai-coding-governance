import * as vscode from "vscode";
import { SonarGuard, LOCAL_KEY_SECRET, AuthHeader, normalizeBaseUrl, testLocalLlm } from "./guard";
import {
  SERVER_TOKEN_SECRET,
  LAST_IDE_FOR_LEGACY_SERVER,
  bindProject,
  ideStatus,
  installSonarIde,
  normalizeServerUrl,
  recommendedIdeVersion,
  serverConfig,
  testServer,
} from "./sonar";

const AUTH_HEADERS: AuthHeader[] = ["bearer", "api-key", "x-api-key", "none"];

/** The Sonar Guard sidebar: setup (server → SonarQube for IDE → fixer) + live runs. */
export class SidebarProvider implements vscode.WebviewViewProvider {
  static readonly viewId = "sonarGuard.setup";
  private view?: vscode.WebviewView;

  constructor(private readonly context: vscode.ExtensionContext, private readonly guard: SonarGuard) {
    context.subscriptions.push(
      guard.onDidRun((r) => this.post({ type: "run", run: r })),
      vscode.workspace.onDidChangeConfiguration((e) => {
        if (e.affectsConfiguration("sonarGuard") || e.affectsConfiguration("sonarlint")) {
          void this.sendState();
        }
      }),
      vscode.extensions.onDidChange(() => void this.sendState())
    );
  }

  resolveWebviewView(view: vscode.WebviewView) {
    this.view = view;
    view.webview.options = {
      enableScripts: true,
      localResourceRoots: [vscode.Uri.joinPath(this.context.extensionUri, "media")],
    };
    view.webview.html = this.html(view.webview);
    view.webview.onDidReceiveMessage((m) => this.onMessage(m));
    view.onDidChangeVisibility(() => view.visible && void this.sendState());
  }

  private post(msg: unknown) {
    void this.view?.webview.postMessage(msg);
  }

  private target() {
    return vscode.workspace.workspaceFolders?.length ? vscode.ConfigurationTarget.Workspace : vscode.ConfigurationTarget.Global;
  }

  private async sendState() {
    if (!this.view) {
      return;
    }
    const g = vscode.workspace.getConfiguration("sonarGuard");
    const srv = serverConfig();
    const ide = ideStatus(this.context);
    this.post({
      type: "state",
      hasWorkspace: !!vscode.workspace.workspaceFolders?.length,
      enabled: g.get("enabled", true),
      server: {
        url: srv.url,
        projectKey: srv.projectKey,
        allowSelfSigned: srv.allowSelfSigned,
        hasToken: !!(await this.context.secrets.get(SERVER_TOKEN_SECRET)),
      },
      ide: { ...ide, recommended: recommendedIdeVersion(this.context) ?? "latest", legacyMax: LAST_IDE_FOR_LEGACY_SERVER },
      fixer: g.get("fixer", "off"),
      local: {
        baseUrl: g.get("localLlm.baseUrl", "http://localhost:8000/v1"),
        model: g.get("localLlm.model", "glm-5.3"),
        authHeader: g.get("localLlm.authHeader", "bearer"),
        allowSelfSigned: g.get("localLlm.allowSelfSignedCert", false),
        hasKey: !!(await this.context.secrets.get(LOCAL_KEY_SECRET)),
      },
      copilotFamily: g.get("copilot.modelFamily", ""),
      scope: g.get("scope", "changedLines"),
      trigger: g.get("trigger", "both"),
      maxLlmAttempts: g.get("maxLlmAttempts", 1),
      runs: this.guard.recentRuns(),
    });
  }

  private async onMessage(m: any) {
    const g = vscode.workspace.getConfiguration("sonarGuard");
    const t = this.target();
    try {
      switch (m?.type) {
        case "ready":
          await this.sendState();
          break;
        case "toggle":
          await g.update("enabled", !!m.enabled, t);
          break;

        // ---- step 1: SonarQube server
        case "server:save":
        case "server:test": {
          const s = vscode.workspace.getConfiguration("sonarGuard.server");
          await s.update("url", normalizeServerUrl(m.url), t);
          await s.update("projectKey", String(m.projectKey ?? "").trim(), t);
          await s.update("allowSelfSignedCert", !!m.allowSelfSigned, t);
          const token = String(m.token ?? "").trim();
          if (token) {
            await this.context.secrets.store(SERVER_TOKEN_SECRET, token);
          }
          if (m.type === "server:test") {
            this.post({ type: "server:result", pending: true, text: "Connecting to SonarQube…" });
            const r = await testServer(this.context, serverConfig(), (await this.context.secrets.get(SERVER_TOKEN_SECRET)) ?? "");
            this.post({ type: "server:result", ok: r.ok, text: r.text });
          } else {
            vscode.window.showInformationMessage("Sonar Guard: SonarQube settings saved.");
          }
          await this.sendState();
          break;
        }
        case "server:clearToken":
          await this.context.secrets.delete(SERVER_TOKEN_SECRET);
          await this.sendState();
          break;

        // ---- step 2: SonarQube for IDE
        case "ide:install":
          await installSonarIde(this.context);
          break;
        case "ide:bind":
          await bindProject(serverConfig());
          await this.sendState();
          break;
        case "ide:open":
          await vscode.commands.executeCommand("workbench.view.extension.SonarLint");
          break;

        // ---- step 3: fixer
        case "fixer:save": {
          const fixer = ["off", "local", "copilot"].includes(m.fixer) ? m.fixer : "off";
          await g.update("fixer", fixer, t);
          await g.update("localLlm.baseUrl", normalizeBaseUrl(m.baseUrl), t);
          await g.update("localLlm.model", String(m.model ?? "").trim(), t);
          await g.update("localLlm.authHeader", AUTH_HEADERS.includes(m.authHeader) ? m.authHeader : "bearer", t);
          await g.update("localLlm.allowSelfSignedCert", !!m.allowSelfSigned, t);
          await g.update("copilot.modelFamily", String(m.copilotFamily ?? "").trim(), t);
          const key = String(m.apiKey ?? "").trim();
          if (key) {
            await this.context.secrets.store(LOCAL_KEY_SECRET, key);
          }
          vscode.window.showInformationMessage("Sonar Guard: fixer settings saved.");
          await this.sendState();
          break;
        }
        case "fixer:test": {
          this.post({ type: "fixer:result", pending: true, text: "Connecting to the local LLM…" });
          const key = String(m.apiKey ?? "").trim() || (await this.context.secrets.get(LOCAL_KEY_SECRET)) || "";
          const r = await testLocalLlm({
            baseUrl: normalizeBaseUrl(m.baseUrl),
            model: String(m.model ?? "").trim(),
            apiKey: key,
            authHeader: AUTH_HEADERS.includes(m.authHeader) ? m.authHeader : "bearer",
            allowSelfSigned: !!m.allowSelfSigned,
            extraBody: g.get("localLlm.extraBody", {}),
          });
          this.post({ type: "fixer:result", ok: r.ok, text: r.text + (r.ok || key ? "" : " (no API key was sent)") });
          break;
        }
        case "fixer:clearKey":
          await this.context.secrets.delete(LOCAL_KEY_SECRET);
          await this.sendState();
          break;

        // ---- behavior
        case "behavior:save":
          await g.update("scope", m.scope === "file" ? "file" : "changedLines", t);
          await g.update("trigger", ["aiEdit", "save", "both"].includes(m.trigger) ? m.trigger : "both", t);
          await g.update("maxLlmAttempts", Math.max(0, Math.min(2, Number(m.maxLlmAttempts) || 0)), t);
          vscode.window.showInformationMessage("Sonar Guard: behavior saved.");
          break;

        // ---- actions
        case "check":
          await this.guard.checkActiveEditor();
          break;
        case "log":
          this.guard.showLog();
          break;
        case "settings":
          await vscode.commands.executeCommand("workbench.action.openSettings", "@ext:sonar-guard.sonar-guard");
          break;
      }
    } catch (e: any) {
      vscode.window.showErrorMessage(`Sonar Guard: ${e?.message ?? e}`);
    }
  }

  private html(webview: vscode.Webview): string {
    const nonce = Array.from({ length: 32 }, () => "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"[Math.floor(Math.random() * 62)]).join("");
    const logo = webview.asWebviewUri(vscode.Uri.joinPath(this.context.extensionUri, "media", "logo-96.png"));
    const csp = [`default-src 'none'`, `img-src ${webview.cspSource} data:`, `style-src ${webview.cspSource} 'unsafe-inline'`, `script-src 'nonce-${nonce}'`].join("; ");
    return /* html */ `<!doctype html>
<html lang="en"><head>
<meta charset="utf-8" />
<meta http-equiv="Content-Security-Policy" content="${csp}" />
<meta name="viewport" content="width=device-width, initial-scale=1" />
<style>
  :root { --ok:#22c55e; --bad:#f87171; --warn:#fbbf24; --accent:#38bdf8; --r:8px; --line:var(--vscode-widget-border, rgba(128,128,128,.25)); }
  * { box-sizing:border-box; }
  body { margin:0; padding:12px 12px 24px; font-family:var(--vscode-font-family); font-size:12.5px; color:var(--vscode-foreground); background:transparent; }
  header { display:flex; align-items:center; gap:10px; margin-bottom:12px; }
  header img { width:34px; height:34px; border-radius:8px; }
  header .t { flex:1; min-width:0; }
  header .t b { display:block; font-size:14px; }
  header .t span { opacity:.7; font-size:11.5px; }
  .tog { position:relative; width:38px; height:21px; flex:none; padding:0; border-radius:999px; background:var(--vscode-input-background); border:1px solid var(--line); cursor:pointer; transition:.15s; }
  .tog:after { content:""; position:absolute; width:15px; height:15px; left:2px; top:2px; border-radius:50%; background:var(--vscode-foreground); opacity:.55; transition:.15s; }
  .tog.on { background:var(--ok); border-color:var(--ok); }
  .tog.on:after { transform:translateX(17px); background:#fff; opacity:1; }
  .tog:hover { filter:none; }
  .card { border:1px solid var(--line); border-radius:var(--r); padding:10px 11px 11px; margin-bottom:10px; background:var(--vscode-sideBarSectionHeader-background, transparent); }
  .card h3 { display:flex; align-items:center; gap:8px; margin:0 0 6px; font-size:12.5px; }
  .num { width:19px; height:19px; border-radius:50%; display:inline-grid; place-items:center; font-size:11px; font-weight:700; background:var(--vscode-badge-background); color:var(--vscode-badge-foreground); flex:none; }
  .num.done { background:var(--ok); color:#06210f; }
  .num.err { background:var(--bad); color:#2b0707; }
  h3 .chip { margin-left:auto; }
  .chip { font-size:10.5px; font-weight:600; padding:2px 7px; border-radius:999px; white-space:nowrap; }
  .chip.ok { background:rgba(34,197,94,.16); color:var(--ok); }
  .chip.bad { background:rgba(248,113,113,.16); color:var(--bad); }
  .chip.warn { background:rgba(251,191,36,.16); color:var(--warn); }
  .chip.mute { background:rgba(128,128,128,.16); opacity:.85; }
  p.hint { margin:2px 0 8px; opacity:.72; line-height:1.4; font-size:11.5px; }
  label { display:block; font-size:11px; opacity:.8; margin:8px 0 3px; }
  input[type=text], input[type=password], select { width:100%; font:inherit; padding:5px 7px; border-radius:5px; border:1px solid var(--vscode-input-border, var(--line)); background:var(--vscode-input-background); color:var(--vscode-input-foreground); }
  input:focus, select:focus { outline:1px solid var(--vscode-focusBorder); outline-offset:-1px; }
  .check { display:flex; align-items:center; gap:6px; margin-top:8px; font-size:11.5px; opacity:.85; }
  .row { display:flex; gap:6px; flex-wrap:wrap; margin-top:10px; }
  button { font:inherit; font-size:12px; font-weight:600; border:none; border-radius:5px; padding:5px 10px; cursor:pointer; background:var(--vscode-button-background); color:var(--vscode-button-foreground); }
  button.sec { background:var(--vscode-button-secondaryBackground); color:var(--vscode-button-secondaryForeground); }
  button:hover { filter:brightness(1.1); }
  .link { background:none; color:var(--vscode-textLink-foreground); padding:0; font-weight:500; }
  .result { margin-top:8px; font-size:11.5px; line-height:1.4; }
  .result:empty { display:none; }
  .seg { display:flex; border:1px solid var(--line); border-radius:6px; overflow:hidden; margin-top:4px; }
  .seg button { flex:1; border-radius:0; background:transparent; color:var(--vscode-foreground); font-weight:500; padding:6px 4px; }
  .seg button + button { border-left:1px solid var(--line); }
  .seg button.on { background:var(--vscode-button-background); color:var(--vscode-button-foreground); font-weight:600; }
  .kv { display:grid; grid-template-columns:auto 1fr; gap:3px 10px; font-size:11.5px; margin:4px 0 2px; }
  .kv span:nth-child(odd) { opacity:.65; }
  details summary { cursor:pointer; font-weight:600; font-size:12.5px; }
  .runs { border:1px solid var(--line); border-radius:var(--r); overflow:hidden; }
  .run { padding:7px 10px; border-top:1px solid var(--line); }
  .run:first-child { border-top:none; }
  .run .f { display:flex; gap:6px; align-items:center; }
  .run .f b { flex:1; min-width:0; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; font-weight:600; }
  .run .m { opacity:.65; font-size:11px; margin-top:2px; }
  .empty { padding:14px; text-align:center; opacity:.6; font-size:11.5px; }
  .section-t { display:flex; align-items:center; justify-content:space-between; margin:14px 0 6px; font-weight:600; }
  .hidden { display:none !important; }
</style></head>
<body>
<header>
  <img src="${logo}" alt="" />
  <div class="t"><b>Sonar Guard</b><span id="sub">Copilot code, checked against your SonarQube rules</span></div>
  <button class="tog" id="enabled" role="switch" aria-checked="false" title="Enable / disable Sonar Guard"></button>
</header>

<div id="nows" class="card hidden"><p class="hint" style="margin:0">Open your project folder to configure Sonar Guard for it.</p></div>

<!-- STEP 1 -->
<div class="card">
  <h3><span class="num" id="n1">1</span>SonarQube server <span class="chip mute" id="c1">not set</span></h3>
  <p class="hint">Your company server and project. Rules come from its Quality Profile and are never sent to a model.</p>
  <label>Server URL</label><input type="text" id="s_url" placeholder="https://sonar.company.com" />
  <label>Project key</label><input type="text" id="s_key" placeholder="my-service" />
  <label>User token <span id="s_tokstate"></span></label><input type="password" id="s_token" autocomplete="off" placeholder="squ_… (kept in VS Code secret storage)" />
  <div class="check"><input type="checkbox" id="s_self" /><span>Allow self-signed / internal-CA certificate</span></div>
  <div class="row"><button id="s_test">Save &amp; test</button><button class="sec" id="s_save">Save</button><button class="link" id="s_clear">Clear token</button></div>
  <div class="result" id="s_res"></div>
</div>

<!-- STEP 2 -->
<div class="card">
  <h3><span class="num" id="n2">2</span>SonarQube for IDE <span class="chip mute" id="c2">checking…</span></h3>
  <p class="hint">The analysis engine. Sonar Guard reads its findings and applies its quick fixes.</p>
  <div class="kv" id="ide_kv"></div>
  <div class="result" id="ide_msg"></div>
  <div class="row"><button id="ide_install">Install</button><button class="sec" id="ide_bind">Bind project</button><button class="link" id="ide_open">Open SonarQube panel</button></div>
</div>

<!-- STEP 3 -->
<div class="card">
  <h3><span class="num" id="n3">3</span>Fix what quick fixes can't <span class="chip mute" id="c3">off</span></h3>
  <p class="hint">Runs once, only for findings left after Sonar's own quick fixes. Only the finding + a code excerpt is sent.</p>
  <div class="seg" id="seg">
    <button data-v="off">Off</button><button data-v="local">Local LLM</button><button data-v="copilot">Copilot</button>
  </div>
  <div id="f_local">
    <label>Base URL (OpenAI-compatible)</label><input type="text" id="l_url" placeholder="http://llm.company:8000/v1" />
    <label>Model</label><input type="text" id="l_model" placeholder="glm-5.3" />
    <label>API key <span id="l_keystate"></span></label><input type="password" id="l_key" autocomplete="off" placeholder="leave empty to keep the stored key" />
    <label>Auth header</label>
    <select id="l_auth"><option value="bearer">Authorization: Bearer &lt;key&gt;</option><option value="api-key">api-key: &lt;key&gt;</option><option value="x-api-key">x-api-key: &lt;key&gt;</option><option value="none">No auth</option></select>
    <div class="check"><input type="checkbox" id="l_self" /><span>Allow self-signed / internal-CA certificate</span></div>
  </div>
  <div id="f_copilot">
    <label>Copilot model family (optional)</label><input type="text" id="c_family" placeholder="empty = first available, e.g. gpt-4.1" />
  </div>
  <div class="row"><button id="f_save">Save</button><button class="sec" id="f_test">Test connection</button><button class="link" id="f_clear">Clear key</button></div>
  <div class="result" id="f_res"></div>
</div>

<details class="card">
  <summary>Behavior</summary>
  <label>Check</label>
  <select id="b_scope"><option value="changedLines">Changed lines only (recommended)</option><option value="file">Whole file</option></select>
  <label>Run when</label>
  <select id="b_trigger"><option value="both">AI edit + save</option><option value="aiEdit">AI edit only</option><option value="save">Save only</option></select>
  <label>Max model rounds</label>
  <select id="b_max"><option value="1">1 — single shot</option><option value="2">2</option><option value="0">0 — never call a model</option></select>
  <div class="row"><button id="b_save">Save</button><button class="link" id="b_more">All settings…</button></div>
</details>

<div class="section-t"><span>Recent runs</span><span><button class="link" id="r_check">Check current file</button> · <button class="link" id="r_log">Log</button></span></div>
<div class="runs" id="runs"><div class="empty">No runs yet. Let Copilot write some code.</div></div>

<script nonce="${nonce}">
  const vscode = acquireVsCodeApi();
  const $ = (id) => document.getElementById(id);
  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]));
  const chip = (cls, t) => '<span class="chip ' + cls + '">' + esc(t) + '</span>';
  let fixer = "off";
  let runs = [];

  function setFixer(v){ fixer=v; document.querySelectorAll("#seg button").forEach(b=>b.classList.toggle("on", b.dataset.v===v));
    $("f_local").classList.toggle("hidden", v!=="local"); $("f_copilot").classList.toggle("hidden", v!=="copilot");
    $("f_test").classList.toggle("hidden", v!=="local"); $("f_clear").classList.toggle("hidden", v!=="local"); }
  function step(n, cls, text){ $("n"+n).className="num"+(cls==="ok"?" done":cls==="bad"?" err":""); $("c"+n).className="chip "+cls; $("c"+n).textContent=text; }
  function result(id, m){ $(id).innerHTML = m.pending ? '<span class="chip mute">'+esc(m.text)+'</span>' : chip(m.ok?"ok":"bad", m.ok?"OK":"Failed")+' '+esc(m.text); }

  function renderRuns(){
    const el=$("runs");
    if(!runs.length){ el.innerHTML='<div class="empty">No runs yet. Let Copilot write some code.</div>'; return; }
    el.innerHTML = runs.slice(0,12).map(r=>{
      const fixed = r.found - r.remaining;
      const st = r.remaining ? chip("warn", r.remaining+" left") : r.found ? chip("ok", fixed+" fixed") : chip("ok","clean");
      const t = new Date(r.ts).toLocaleTimeString([], {hour:"2-digit",minute:"2-digit"});
      const llm = r.llmCalls ? " · "+r.fixer+" ×"+r.llmCalls+" (~"+Math.round(r.llmPromptChars/4)+" tok)" : "";
      const rules = r.remainingRules && r.remainingRules.length ? '<div class="m">left: '+esc(r.remainingRules.join(", "))+'</div>' : "";
      return '<div class="run"><div class="f"><b title="'+esc(r.file)+'">'+esc(r.file.split("/").pop())+'</b>'+st+'</div>'+
        '<div class="m">'+t+' · '+esc(r.trigger)+' · found '+r.found+' · quick-fixed '+r.autoFixed+llm+'</div>'+rules+'</div>';
    }).join("");
  }

  function render(s){
    $("nows").classList.toggle("hidden", s.hasWorkspace);
    $("enabled").classList.toggle("on", !!s.enabled); $("enabled").setAttribute("aria-checked", String(!!s.enabled));
    $("sub").textContent = s.enabled ? "On — checking Copilot code against your SonarQube rules" : "Off — Copilot code is not checked";
    // step 1
    $("s_url").value=s.server.url; $("s_key").value=s.server.projectKey; $("s_self").checked=!!s.server.allowSelfSigned; $("s_token").value="";
    $("s_tokstate").innerHTML = s.server.hasToken ? chip("ok","stored") : chip("mute","none");
    if(!s.server.url || !s.server.projectKey) step(1,"mute","not set");
    else if(s.ide.serverVersion) step(1,"ok","SonarQube "+s.ide.serverVersion.split(".").slice(0,3).join("."));
    else step(1,"warn","not tested");
    // step 2
    const ide=s.ide;
    let kv = '<span>Installed</span><span>'+(ide.installed? esc(ide.version) : "no")+'</span>';
    kv += '<span>Needed</span><span>'+(ide.recommended==="latest" ? "latest" : "≤ "+esc(ide.legacyMax)+" (server older than 2025.1)")+'</span>';
    kv += '<span>Project</span><span>'+(ide.bound? esc(ide.boundProjectKey) : "not bound")+'</span>';
    $("ide_kv").innerHTML = kv;
    let msg="";
    if(!ide.installed){ step(2,"bad","missing"); $("ide_install").textContent = ide.recommended==="latest" ? "Install" : "Install "+ide.legacyMax; $("ide_install").classList.remove("hidden"); }
    else if(ide.compat==="too-new"){ step(2,"bad","version too new");
      msg = chip("bad","Incompatible")+" SonarQube for IDE "+esc(ide.version)+" cannot connect to SonarQube "+esc(ide.serverVersion)+". Install "+esc(ide.legacyMax)+" and turn off its auto-update.";
      $("ide_install").textContent="Install "+ide.legacyMax; $("ide_install").classList.remove("hidden"); }
    else { $("ide_install").classList.add("hidden");
      if(!ide.bound) step(2,"warn","not bound"); else step(2,"ok","bound"); }
    if(ide.installed && ide.compat==="unknown") msg = msg || '<span class="chip mute">Test the server in step 1 to check version compatibility.</span>';
    $("ide_msg").innerHTML = msg;
    $("ide_bind").classList.toggle("hidden", !ide.installed);
    // step 3
    setFixer(s.fixer);
    $("l_url").value=s.local.baseUrl; $("l_model").value=s.local.model; $("l_auth").value=s.local.authHeader; $("l_self").checked=!!s.local.allowSelfSigned; $("l_key").value="";
    $("l_keystate").innerHTML = s.local.hasKey ? chip("ok","stored") : chip("mute","none");
    $("c_family").value=s.copilotFamily;
    step(3, s.fixer==="off" ? "mute" : "ok", s.fixer==="off" ? "quick fixes only" : s.fixer==="local" ? "local LLM" : "Copilot");
    // behavior
    $("b_scope").value=s.scope; $("b_trigger").value=s.trigger; $("b_max").value=String(s.maxLlmAttempts);
    runs = s.runs || []; renderRuns();
  }

  const serverMsg = (type) => ({ type, url:$("s_url").value, projectKey:$("s_key").value, token:$("s_token").value, allowSelfSigned:$("s_self").checked });
  const fixerMsg = (type) => ({ type, fixer, baseUrl:$("l_url").value, model:$("l_model").value, apiKey:$("l_key").value, authHeader:$("l_auth").value, allowSelfSigned:$("l_self").checked, copilotFamily:$("c_family").value });

  $("enabled").onclick = () => { const on = !$("enabled").classList.contains("on"); $("enabled").classList.toggle("on", on); vscode.postMessage({ type:"toggle", enabled:on }); };
  $("s_test").onclick = () => vscode.postMessage(serverMsg("server:test"));
  $("s_save").onclick = () => vscode.postMessage(serverMsg("server:save"));
  $("s_clear").onclick = () => vscode.postMessage({ type:"server:clearToken" });
  $("ide_install").onclick = () => vscode.postMessage({ type:"ide:install" });
  $("ide_bind").onclick = () => vscode.postMessage({ type:"ide:bind" });
  $("ide_open").onclick = () => vscode.postMessage({ type:"ide:open" });
  document.querySelectorAll("#seg button").forEach(b => b.onclick = () => setFixer(b.dataset.v));
  $("f_save").onclick = () => vscode.postMessage(fixerMsg("fixer:save"));
  $("f_test").onclick = () => vscode.postMessage(fixerMsg("fixer:test"));
  $("f_clear").onclick = () => vscode.postMessage({ type:"fixer:clearKey" });
  $("b_save").onclick = () => vscode.postMessage({ type:"behavior:save", scope:$("b_scope").value, trigger:$("b_trigger").value, maxLlmAttempts:Number($("b_max").value) });
  $("b_more").onclick = () => vscode.postMessage({ type:"settings" });
  $("r_check").onclick = () => vscode.postMessage({ type:"check" });
  $("r_log").onclick = () => vscode.postMessage({ type:"log" });

  window.addEventListener("message", (ev) => {
    const m = ev.data;
    if (m.type==="state") render(m);
    else if (m.type==="server:result") result("s_res", m);
    else if (m.type==="fixer:result") result("f_res", m);
    else if (m.type==="run") { runs.unshift(m.run); runs = runs.slice(0,30); renderRuns(); }
  });
  vscode.postMessage({ type:"ready" });
</script>
</body></html>`;
  }
}
