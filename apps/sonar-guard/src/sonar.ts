import * as vscode from "vscode";
import * as http from "http";
import * as https from "https";
import * as path from "path";
import * as fs from "fs";

/** SonarQube server connection + SonarQube for IDE (Connected Mode) helpers. */

export const SONAR_EXT_ID = "SonarSource.sonarlint-vscode";
export const SERVER_TOKEN_SECRET = "sonarGuard.server.token";
/** Last SonarQube for IDE (VS Code) release that still connects to servers older than 2025.1. */
export const LAST_IDE_FOR_LEGACY_SERVER = "5.5.0";
const LAST_SERVER_VERSION_KEY = "sonarGuard.lastServerVersion";

export interface ServerConfig {
  url: string;
  projectKey: string;
  allowSelfSigned: boolean;
}

export function serverConfig(): ServerConfig {
  const c = vscode.workspace.getConfiguration("sonarGuard.server");
  return {
    url: normalizeServerUrl(c.get("url", "")),
    projectKey: c.get("projectKey", "").trim(),
    allowSelfSigned: c.get("allowSelfSignedCert", false),
  };
}

export function normalizeServerUrl(u: string): string {
  return String(u ?? "").trim().replace(/\/+$/, "").replace(/\/(dashboard|projects)(\?.*)?$/i, "");
}

// ------------------------------------------------------------------ HTTP

interface HttpResult {
  status: number;
  body: string;
}

function get(url: string, token: string, allowSelfSigned: boolean): Promise<HttpResult> {
  return new Promise((resolve, reject) => {
    let u: URL;
    try {
      u = new URL(url);
    } catch {
      reject(new Error(`invalid URL "${url}"`));
      return;
    }
    const isHttps = u.protocol === "https:";
    const req = (isHttps ? https : http).request(
      u,
      {
        method: "GET",
        timeout: 15000,
        headers: {
          Accept: "application/json",
          // SonarQube: user token as basic-auth username, empty password (works on 9.9 and 2025.x).
          ...(token ? { Authorization: "Basic " + Buffer.from(`${token}:`).toString("base64") } : {}),
        },
        ...(isHttps && allowSelfSigned ? { rejectUnauthorized: false } : {}),
      },
      (res) => {
        let body = "";
        res.setEncoding("utf8");
        res.on("data", (d) => (body += d));
        res.on("end", () => resolve({ status: res.statusCode ?? 0, body }));
      }
    );
    req.on("timeout", () => req.destroy(new Error("timeout after 15 s")));
    req.on("error", reject);
    req.end();
  });
}

function explainNetError(e: any): string {
  const code = e?.code ?? "";
  if (code === "ECONNREFUSED") {
    return "Connection refused — check the server URL and port.";
  }
  if (code === "ENOTFOUND" || code === "EAI_AGAIN") {
    return "Host not found — check the URL, VPN or DNS.";
  }
  if (/CERT|SELF_SIGNED|UNABLE_TO_VERIFY/i.test(code) || /certificate/i.test(e?.message ?? "")) {
    return `TLS certificate not trusted (${code || e.message}). Enable "Allow self-signed certificate" for an internal CA.`;
  }
  return e?.message ?? String(e);
}

// ------------------------------------------------------------- versions

export function parseVersion(v: string): number[] {
  return String(v ?? "")
    .split(/[.\-]/)
    .map((x) => parseInt(x, 10))
    .filter((n) => !Number.isNaN(n));
}

export function compareVersions(a: string, b: string): number {
  const x = parseVersion(a);
  const y = parseVersion(b);
  for (let i = 0; i < Math.max(x.length, y.length); i++) {
    const d = (x[i] ?? 0) - (y[i] ?? 0);
    if (d !== 0) {
      return d;
    }
  }
  return 0;
}

/**
 * Current SonarQube for IDE releases need SonarQube Server ≥ 2025.1 or
 * Community Build ≥ 25.1. Older servers (9.9 LTA, 10.x, CB 24.x) need
 * SonarQube for IDE ≤ 5.5.0.
 */
export function isModernServer(version: string): boolean {
  const [major = 0, minor = 0] = parseVersion(version);
  if (major >= 2000) {
    return major > 2025 || (major === 2025 && minor >= 1);
  }
  return major >= 25 && major < 100;
}

export interface IdeStatus {
  installed: boolean;
  version?: string;
  /** "ok" | "too-new" (needs ≤ 5.5.0 for this server) | "unknown" (server version not known yet) */
  compat: "ok" | "too-new" | "unknown" | "missing";
  serverVersion?: string;
  bound: boolean;
  boundProjectKey?: string;
  boundConnectionId?: string;
}

export function ideStatus(context: vscode.ExtensionContext): IdeStatus {
  const ext = vscode.extensions.getExtension(SONAR_EXT_ID);
  const serverVersion = context.workspaceState.get<string>(LAST_SERVER_VERSION_KEY);
  const sl = vscode.workspace.getConfiguration("sonarlint");
  const project = sl.get<{ connectionId?: string; projectKey?: string }>("connectedMode.project");
  const st: IdeStatus = {
    installed: !!ext,
    version: ext?.packageJSON?.version,
    compat: "unknown",
    serverVersion,
    bound: !!project?.projectKey,
    boundProjectKey: project?.projectKey,
    boundConnectionId: project?.connectionId,
  };
  if (!ext) {
    st.compat = "missing";
  } else if (serverVersion) {
    st.compat =
      isModernServer(serverVersion) || compareVersions(st.version ?? "0", LAST_IDE_FOR_LEGACY_SERVER) <= 0 ? "ok" : "too-new";
  }
  return st;
}

/** Version of SonarQube for IDE to install for the known server (undefined = latest). */
export function recommendedIdeVersion(context: vscode.ExtensionContext): string | undefined {
  const v = context.workspaceState.get<string>(LAST_SERVER_VERSION_KEY);
  return v && !isModernServer(v) ? LAST_IDE_FOR_LEGACY_SERVER : undefined;
}

// --------------------------------------------------------- server test

export interface ServerTestResult {
  ok: boolean;
  text: string;
  version?: string;
  qualityGate?: string;
}

export async function testServer(
  context: vscode.ExtensionContext,
  cfg: ServerConfig,
  token: string
): Promise<ServerTestResult> {
  if (!cfg.url) {
    return { ok: false, text: "Enter the SonarQube server URL." };
  }
  if (!cfg.projectKey) {
    return { ok: false, text: "Enter the project key." };
  }
  let version = "";
  try {
    const v = await get(`${cfg.url}/api/server/version`, token, cfg.allowSelfSigned);
    if (v.status === 200 && /^\d/.test(v.body.trim())) {
      version = v.body.trim();
      await context.workspaceState.update(LAST_SERVER_VERSION_KEY, version);
    } else if (v.status === 404) {
      return { ok: false, text: "No SonarQube API at this URL (HTTP 404). Use the server root, e.g. https://sonar.company.com" };
    } else if (v.status !== 401 && v.status !== 403) {
      return { ok: false, text: `Unexpected response from /api/server/version (HTTP ${v.status}).` };
    }

    if (!token) {
      return { ok: false, version, text: `Server reachable${version ? ` (SonarQube ${version})` : ""}, but no token is set.` };
    }
    const auth = await get(`${cfg.url}/api/authentication/validate`, token, cfg.allowSelfSigned);
    if (auth.status !== 200 || !/"valid"\s*:\s*true/.test(auth.body)) {
      return { ok: false, version, text: "Token rejected. Create a User Token in SonarQube (My Account → Security) and paste it here." };
    }
    if (!version) {
      const v2 = await get(`${cfg.url}/api/server/version`, token, cfg.allowSelfSigned);
      version = v2.status === 200 ? v2.body.trim() : "";
      if (version) {
        await context.workspaceState.update(LAST_SERVER_VERSION_KEY, version);
      }
    }
    const comp = await get(
      `${cfg.url}/api/components/show?component=${encodeURIComponent(cfg.projectKey)}`,
      token,
      cfg.allowSelfSigned
    );
    if (comp.status === 404) {
      return { ok: false, version, text: `Connected, but project "${cfg.projectKey}" was not found. Check the project key.` };
    }
    if (comp.status === 403) {
      return { ok: false, version, text: `Connected, but the token has no Browse permission on "${cfg.projectKey}".` };
    }
    if (comp.status !== 200) {
      return { ok: false, version, text: `Project lookup failed (HTTP ${comp.status}).` };
    }
    let qualityGate: string | undefined;
    const qg = await get(
      `${cfg.url}/api/qualitygates/project_status?projectKey=${encodeURIComponent(cfg.projectKey)}`,
      token,
      cfg.allowSelfSigned
    );
    if (qg.status === 200) {
      qualityGate = /"status"\s*:\s*"(\w+)"/.exec(qg.body)?.[1];
    }
    return {
      ok: true,
      version,
      qualityGate,
      text: `Connected · SonarQube ${version || "?"} · project ${cfg.projectKey}${qualityGate ? ` · Quality Gate ${qualityGate}` : ""}`,
    };
  } catch (e: any) {
    return { ok: false, version, text: explainNetError(e) };
  }
}

// ------------------------------------------------- SonarQube for IDE setup

/** Installs SonarQube for IDE (pinned to 5.5.0 for servers older than 2025.1) via the VS Code CLI. */
export async function installSonarIde(context: vscode.ExtensionContext): Promise<void> {
  const version = recommendedIdeVersion(context);
  const spec = version ? `${SONAR_EXT_ID}@${version}` : SONAR_EXT_ID;
  if (!version) {
    await vscode.commands.executeCommand("workbench.extensions.installExtension", SONAR_EXT_ID);
    vscode.window.showInformationMessage("Sonar Guard: SonarQube for IDE installed. Reload the window when prompted.");
    return;
  }
  const cli = codeCli();
  const term = vscode.window.createTerminal({ name: "Sonar Guard setup" });
  term.show();
  term.sendText(`${cli} --install-extension ${spec} --force`);
  const choice = await vscode.window.showInformationMessage(
    `Sonar Guard: installing SonarQube for IDE ${version} (the last release that supports your SonarQube server). ` +
      "Turn off auto-update for it (Extensions → SonarQube for IDE → right-click → Auto Update), then restart VS Code.",
    "Open Extensions"
  );
  if (choice === "Open Extensions") {
    void vscode.commands.executeCommand("workbench.extensions.search", `@installed ${SONAR_EXT_ID}`);
  }
}

function codeCli(): string {
  const appRoot = vscode.env.appRoot;
  const candidates =
    process.platform === "win32"
      ? [path.join(appRoot, "..", "..", "bin", "code.cmd"), path.join(appRoot, "bin", "code.cmd")]
      : [path.join(appRoot, "bin", "code"), path.join(appRoot, "..", "..", "bin", "code")];
  const found = candidates.find((p) => fs.existsSync(p));
  return found ? `"${found}"` : "code";
}

/**
 * Binds this workspace to the project in SonarQube for IDE (Connected Mode).
 * Reuses a connection to the same server URL if one exists; the token itself
 * is entered once in SonarQube for IDE, which keeps it in its own secret storage.
 */
export async function bindProject(cfg: ServerConfig): Promise<void> {
  if (!cfg.url || !cfg.projectKey) {
    vscode.window.showErrorMessage("Sonar Guard: save the server URL and project key first.");
    return;
  }
  if (!vscode.workspace.workspaceFolders?.length) {
    vscode.window.showErrorMessage("Sonar Guard: open your project folder first.");
    return;
  }
  if (/sonarcloud\.io/i.test(cfg.url)) {
    vscode.window.showInformationMessage(
      `Sonar Guard: for SonarQube Cloud, add the connection in the SonarQube for IDE view (Connected Mode) and bind project ${cfg.projectKey}.`
    );
    return;
  }
  const sl = vscode.workspace.getConfiguration("sonarlint");
  const conns: any[] = [...(sl.get<any[]>("connectedMode.connections.sonarqube") ?? [])];
  let conn = conns.find((c) => normalizeServerUrl(c.serverUrl) === cfg.url);
  if (!conn) {
    conn = { connectionId: "sonar-guard", serverUrl: cfg.url };
    conns.push(conn);
    await sl.update("connectedMode.connections.sonarqube", conns, vscode.ConfigurationTarget.Global);
  }
  await sl.update(
    "connectedMode.project",
    { connectionId: conn.connectionId ?? "sonar-guard", projectKey: cfg.projectKey },
    vscode.ConfigurationTarget.Workspace
  );
  const open = "Open SonarQube for IDE";
  const c = await vscode.window.showInformationMessage(
    `Sonar Guard: bound to ${cfg.projectKey} on ${cfg.url}. If SonarQube for IDE asks for a token, enter the same User Token once.`,
    open
  );
  if (c === open) {
    void vscode.commands.executeCommand("workbench.view.extension.SonarLint");
  }
}
