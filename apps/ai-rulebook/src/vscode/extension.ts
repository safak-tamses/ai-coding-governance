import { randomBytes } from "node:crypto";
import { promises as fs, readFileSync } from "node:fs";
import * as path from "node:path";
import * as vscode from "vscode";
import { autoSync, computePlan, loadWorkspace, CONFIG_PATH } from "../core/engine";
import { HOST_METHODS, type HostInfo } from "../core/host";
import { FsHost } from "../node/fsHost";

class VsHost extends FsHost {
  /** Set while the panel itself writes rules.json, so the file watcher does not sync twice. */
  lastUiWrite = 0;

  async info(): Promise<HostInfo> {
    const kind = vscode.window.activeColorTheme.kind;
    const light = kind === vscode.ColorThemeKind.Light || kind === vscode.ColorThemeKind.HighContrastLight;
    return {
      ide: "vscode",
      lang: vscode.env.language,
      workspace: vscode.workspace.workspaceFolders?.[0]?.name ?? null,
      version: String(vscode.extensions.getExtension("ai-rulebook.ai-rulebook")?.packageJSON?.version ?? ""),
      theme: light ? "light" : "dark",
    };
  }
  async writeFiles(files: { path: string; content: string; executable?: boolean }[]) {
    if (files.some((f) => f.path === CONFIG_PATH)) this.lastUiWrite = Date.now();
    await super.writeFiles(files);
  }
  async openFile(p: string) {
    const uri = vscode.Uri.file(path.join(this.root, ...p.split("/")));
    await vscode.window.showTextDocument(uri, { preview: false });
  }
  async openUrl(url: string) {
    if (/^https:\/\//.test(url)) await vscode.env.openExternal(vscode.Uri.parse(url));
  }
  async copy(text: string) {
    await vscode.env.clipboard.writeText(text);
  }
  async pickFile(title: string) {
    const res = await vscode.window.showOpenDialog({
      title,
      canSelectMany: false,
      filters: { Documents: ["md", "markdown", "txt", "json", "adoc", "rst"], All: ["*"] },
    });
    if (!res?.[0]) return null;
    const content = await fs.readFile(res[0].fsPath, "utf8");
    return { name: path.basename(res[0].fsPath), content };
  }
  async saveFile(defaultName: string, content: string) {
    const res = await vscode.window.showSaveDialog({ defaultUri: vscode.Uri.file(path.join(this.root, defaultName)) });
    if (!res) return null;
    await fs.writeFile(res.fsPath, content, "utf8");
    return res.fsPath;
  }
  async notify(message: string, kind: "info" | "warn" | "error") {
    const fn = kind === "error" ? vscode.window.showErrorMessage : kind === "warn" ? vscode.window.showWarningMessage : vscode.window.showInformationMessage;
    void fn(`AI Rulebook: ${message}`);
  }
}

export function activate(context: vscode.ExtensionContext) {
  const folder = vscode.workspace.workspaceFolders?.[0];
  const host = folder ? new VsHost(folder.uri.fsPath) : null;
  const webviews = new Set<vscode.Webview>();
  const status = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Left, 50);
  status.command = "aiRulebook.open";
  context.subscriptions.push(status);

  const htmlTemplate = readFileSync(path.join(context.extensionPath, "dist", "webui.html"), "utf8");
  const attach = (webview: vscode.Webview) => {
    webview.options = { enableScripts: true, localResourceRoots: [] };
    const nonce = randomBytes(16).toString("base64");
    const csp = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:; script-src 'nonce-${nonce}';">`;
    webview.html = htmlTemplate.replace("<!--CSP-->", csp).replace("<script>", `<script nonce="${nonce}">`);
    webviews.add(webview);
    return webview.onDidReceiveMessage(async (msg: { id: number; method: string; params: unknown[] }) => {
      if (!msg || typeof msg.id !== "number") return;
      try {
        if (!(HOST_METHODS as readonly string[]).includes(msg.method)) throw new Error(`Unknown method ${msg.method}`);
        const target: any = host ?? emptyHost;
        const result = await target[msg.method](...(msg.params ?? []));
        void webview.postMessage({ id: msg.id, result: result ?? null });
      } catch (e) {
        void webview.postMessage({ id: msg.id, error: (e as Error).message });
      }
    });
  };
  const broadcast = (event: string, data?: unknown) => webviews.forEach((w) => void w.postMessage({ event, data }));

  // Sidebar view
  context.subscriptions.push(
    vscode.window.registerWebviewViewProvider(
      "aiRulebook.panel",
      {
        resolveWebviewView(view) {
          const sub = attach(view.webview);
          view.onDidDispose(() => {
            sub.dispose();
            webviews.delete(view.webview);
          });
          view.onDidChangeVisibility(() => view.visible && broadcast("refresh"));
        },
      },
      { webviewOptions: { retainContextWhenHidden: true } }
    )
  );

  // Full editor-area panel
  let panel: vscode.WebviewPanel | undefined;
  const openFull = () => {
    if (panel) return panel.reveal();
    panel = vscode.window.createWebviewPanel("aiRulebook.full", "AI Rulebook", vscode.ViewColumn.Active, {
      enableScripts: true,
      retainContextWhenHidden: true,
    });
    panel.iconPath = vscode.Uri.file(path.join(context.extensionPath, "media", "icon.png"));
    const sub = attach(panel.webview);
    panel.onDidDispose(() => {
      sub.dispose();
      if (panel) webviews.delete(panel.webview);
      panel = undefined;
    });
  };

  const refreshStatus = async () => {
    if (!host) return status.hide();
    try {
      const ws = await loadWorkspace(host);
      if (!ws.cfg) {
        status.text = "$(book) AI Rulebook";
        status.tooltip = "Set up company coding standards for Copilot & Claude";
      } else {
        const plan = await computePlan(host, ws, ws.cfg);
        status.text = plan.pending ? `$(sync) Rulebook ${plan.pending}` : "$(book) Rulebook";
        status.tooltip = plan.pending ? `${plan.pending} instruction files to update` : "Copilot & Claude instruction files are up to date";
      }
      status.show();
    } catch {
      status.hide();
    }
  };

  const sync = async (reason: "startup" | "rules-changed" | "manual") => {
    if (!host) return;
    try {
      const r = await autoSync(host);
      const n = (r.result?.written.length ?? 0) + (r.result?.deleted.length ?? 0);
      if (n && reason !== "startup") void vscode.window.setStatusBarMessage(`$(check) AI Rulebook: ${n} files synced`, 4000);
      if (reason === "manual") {
        if (!r.plan) vscode.window.showInformationMessage("AI Rulebook: open the panel to set up rules for this project.", "Open").then((c) => c && vscode.commands.executeCommand("aiRulebook.open"));
        else vscode.window.showInformationMessage(n ? `AI Rulebook: ${n} files synced.` : "AI Rulebook: everything is up to date.");
      }
      if (r.result?.skipped.length && reason !== "startup") {
        void vscode.window.showWarningMessage(`AI Rulebook: ${r.result.skipped.length} hand-edited files were not overwritten. Open the panel to review.`);
      }
      broadcast("refresh");
    } catch (e) {
      if (reason === "manual") vscode.window.showErrorMessage(`AI Rulebook: ${(e as Error).message}`);
    }
    await refreshStatus();
  };

  context.subscriptions.push(
    vscode.commands.registerCommand("aiRulebook.open", () => vscode.commands.executeCommand("workbench.view.extension.aiRulebook")),
    vscode.commands.registerCommand("aiRulebook.openFull", openFull),
    vscode.commands.registerCommand("aiRulebook.sync", () => sync("manual")),
    vscode.window.onDidChangeActiveColorTheme(async () => broadcast("theme", await (host ?? emptyHost).info()))
  );

  if (folder && host) {
    // rules.json changed outside the panel (git pull, branch switch) → sync in the background.
    const watcher = vscode.workspace.createFileSystemWatcher(new vscode.RelativePattern(folder, ".rulebook/{rules,state}.json"));
    let timer: NodeJS.Timeout | undefined;
    const onChange = (uri: vscode.Uri) => {
      clearTimeout(timer);
      timer = setTimeout(() => {
        if (uri.path.endsWith("rules.json") && Date.now() - host.lastUiWrite > 4000) void sync("rules-changed");
        else void refreshStatus();
      }, 800);
    };
    watcher.onDidChange(onChange);
    watcher.onDidCreate(onChange);
    watcher.onDidDelete(onChange);
    context.subscriptions.push(watcher);
    void sync("startup");
  }
}

const emptyHost = new (class extends FsHost {
  constructor() {
    super("/nonexistent-workspace");
  }
  async info(): Promise<HostInfo> {
    return { ide: "vscode", lang: vscode.env.language, workspace: null, version: "" };
  }
})();

export function deactivate() {
  /* disposables handle cleanup */
}
