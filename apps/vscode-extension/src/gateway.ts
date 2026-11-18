import * as vscode from "vscode";
import { ChildProcessWithoutNullStreams, spawn } from "child_process";
import * as fs from "fs";
import * as path from "path";
import { AuditEvent, Decision, GatewayState } from "./types";

/**
 * GatewayController owns the lifecycle of the local gateway-agent process,
 * speaks MCP (LSP-style Content-Length framing) to it over stdio for the
 * built-in demo, and tails the audit JSONL so the UI can stream decisions.
 */
export class GatewayController {
  private proc: ChildProcessWithoutNullStreams | undefined;
  private _state: GatewayState = "stopped";
  private rpcId = 1;
  private readBuffer = Buffer.alloc(0);
  private pending = new Map<number, (msg: any) => void>();

  private auditWatcher: fs.FSWatcher | undefined;
  private auditOffset = 0;

  private readonly _onState = new vscode.EventEmitter<GatewayState>();
  readonly onState = this._onState.event;

  private readonly _onDecision = new vscode.EventEmitter<AuditEvent>();
  readonly onDecision = this._onDecision.event;

  private readonly _onLog = new vscode.EventEmitter<string>();
  readonly onLog = this._onLog.event;

  constructor(private readonly output: vscode.OutputChannel) {}

  get state(): GatewayState {
    return this._state;
  }

  private setState(s: GatewayState) {
    this._state = s;
    this._onState.fire(s);
  }

  private cfg<T>(key: string, fallback: T): T {
    return vscode.workspace.getConfiguration("aigw").get<T>(key, fallback);
  }

  private workspaceRoot(): string | undefined {
    return vscode.workspace.workspaceFolders?.[0]?.uri.fsPath;
  }

  auditFile(): string | undefined {
    const root = this.workspaceRoot();
    if (!root) {
      return undefined;
    }
    return path.join(root, this.cfg("auditPath", ".aigw/audit.jsonl"));
  }

  /** Start the gateway for the current workspace. */
  async start(): Promise<void> {
    if (this._state === "running" || this._state === "starting") {
      return;
    }
    const root = this.workspaceRoot();
    if (!root) {
      vscode.window.showErrorMessage("AIGW: open a folder before starting the gateway.");
      return;
    }

    const binSetting = this.cfg("gatewayPath", "gateway-agent");
    const bin = this.resolveBinary(binSetting);
    if (!bin) {
      this.setState("stopped");
      this.log(`gateway binary not found: ${binSetting}`);
      void this.showBinaryHelp(binSetting);
      return;
    }
    const policiesDir = path.join(root, this.cfg("policiesDir", ".aigw/policies"));
    const auditPath = this.auditFile()!;
    fs.mkdirSync(path.dirname(auditPath), { recursive: true });
    fs.mkdirSync(policiesDir, { recursive: true });

    this.setState("starting");
    this.log(`starting ${bin} (workspace=${root})`);

    try {
      this.proc = spawn(
        bin,
        [
          "-workspace", root,
          "-policies", policiesDir,
          "-audit", auditPath,
          "-provider", this.cfg("provider", "claude-code"),
        ],
        { cwd: root }
      );
    } catch (e: any) {
      this.setState("error");
      vscode.window.showErrorMessage(`AIGW: could not launch gateway (${bin}): ${e.message}`);
      return;
    }

    this.proc.stdout.on("data", (d: Buffer) => this.onStdout(d));
    this.proc.stderr.on("data", (d: Buffer) => this.log(d.toString().trimEnd()));
    this.proc.on("exit", (code) => {
      this.log(`gateway exited (code ${code})`);
      this.proc = undefined;
      if (this._state !== "error") {
        this.setState("stopped");
      }
    });
    this.proc.on("error", (e) => {
      this.setState("error");
      vscode.window.showErrorMessage(
        `AIGW: gateway failed to start. Set "aigw.gatewayPath" to the gateway-agent binary. (${e.message})`
      );
    });

    // The gateway serves MCP on stdio as soon as it is up.
    try {
      await this.rpc("initialize", {});
      this.setState("running");
      this.log("gateway ready — MCP initialized");
      this.startAuditTail();
    } catch (e: any) {
      this.setState("error");
      this.log(`initialize failed: ${e.message}`);
    }
  }

  /** Resolve the gateway binary to an absolute path, or undefined if missing. */
  private resolveBinary(bin: string): string | undefined {
    const isExecutable = (p: string): boolean => {
      try {
        fs.accessSync(p, fs.constants.X_OK);
        return fs.statSync(p).isFile();
      } catch {
        return false;
      }
    };
    // Absolute or relative path given → check it directly.
    if (bin.includes("/") || bin.includes("\\")) {
      const abs = path.isAbsolute(bin)
        ? bin
        : path.join(vscode.workspace.workspaceFolders?.[0]?.uri.fsPath ?? "", bin);
      return isExecutable(abs) ? abs : undefined;
    }
    // Bare name → search PATH (plus common install dirs Homebrew/Go use).
    const dirs = (process.env.PATH ?? "").split(path.delimiter).filter(Boolean);
    const extra = ["/opt/homebrew/bin", "/usr/local/bin", path.join(process.env.HOME ?? "", "go", "bin")];
    for (const dir of [...dirs, ...extra]) {
      const candidate = path.join(dir, bin);
      if (isExecutable(candidate)) {
        return candidate;
      }
    }
    return undefined;
  }

  private async showBinaryHelp(binSetting: string): Promise<void> {
    const buildCmd = "go build -o /usr/local/bin/gateway-agent ./apps/gateway-agent";
    const copyBuild = "Copy build command";
    const setPath = "Set gateway path…";
    const choice = await vscode.window.showErrorMessage(
      `AIGW: the gateway binary "${binSetting}" was not found. Build it from the monorepo, or set "aigw.gatewayPath" to its location.`,
      copyBuild,
      setPath
    );
    if (choice === copyBuild) {
      await vscode.env.clipboard.writeText(buildCmd);
      vscode.window.showInformationMessage(`Copied: ${buildCmd}`);
    } else if (choice === setPath) {
      const picked = await vscode.window.showOpenDialog({
        canSelectFiles: true,
        canSelectMany: false,
        title: "Select the gateway-agent binary",
      });
      if (picked?.[0]) {
        await vscode.workspace
          .getConfiguration("aigw")
          .update("gatewayPath", picked[0].fsPath, vscode.ConfigurationTarget.Global);
        vscode.window.showInformationMessage("AIGW: gateway path saved. Press Start again.");
      }
    }
  }

  stop(): void {
    this.auditWatcher?.close();
    this.auditWatcher = undefined;
    if (this.proc) {
      this.proc.kill("SIGTERM");
      this.proc = undefined;
    }
    this.setState("stopped");
    this.log("gateway stopped");
  }

  /**
   * Built-in demo: send a Java field-injection patch through the gateway and
   * return whether it was denied, plus the feedback the agent would receive.
   */
  async runDemo(): Promise<{ denied: boolean; feedback: string }> {
    if (this._state !== "running") {
      await this.start();
    }
    const resp = await this.rpc("tools/call", {
      name: "workspace.apply_patch",
      arguments: {
        path: "src/Demo.java",
        content: "public class Demo {\n  @Autowired\n  private Repo r;\n}",
      },
    });
    const result = resp?.result ?? {};
    const denied = result.isError === true;
    let feedback = "";
    const content = result.content;
    if (Array.isArray(content) && content[0]?.text) {
      feedback = String(content[0].text);
    }
    return { denied, feedback };
  }

  // ---- MCP framing over stdio ----------------------------------------------

  private rpc(method: string, params: any): Promise<any> {
    return new Promise((resolve, reject) => {
      if (!this.proc) {
        reject(new Error("gateway not running"));
        return;
      }
      const id = this.rpcId++;
      const body = Buffer.from(JSON.stringify({ jsonrpc: "2.0", id, method, params }));
      const timer = setTimeout(() => {
        this.pending.delete(id);
        reject(new Error(`timeout waiting for ${method}`));
      }, 8000);
      this.pending.set(id, (msg) => {
        clearTimeout(timer);
        resolve(msg);
      });
      this.proc.stdin.write(`Content-Length: ${body.length}\r\n\r\n`);
      this.proc.stdin.write(body);
    });
  }

  private onStdout(chunk: Buffer) {
    this.readBuffer = Buffer.concat([this.readBuffer, chunk]);
    // Parse as many complete Content-Length frames as are buffered.
    for (;;) {
      const headerEnd = this.readBuffer.indexOf("\r\n\r\n");
      if (headerEnd === -1) {
        return;
      }
      const header = this.readBuffer.subarray(0, headerEnd).toString();
      const match = /content-length:\s*(\d+)/i.exec(header);
      if (!match) {
        this.readBuffer = this.readBuffer.subarray(headerEnd + 4);
        continue;
      }
      const len = parseInt(match[1], 10);
      const bodyStart = headerEnd + 4;
      if (this.readBuffer.length < bodyStart + len) {
        return; // wait for more data
      }
      const body = this.readBuffer.subarray(bodyStart, bodyStart + len).toString();
      this.readBuffer = this.readBuffer.subarray(bodyStart + len);
      try {
        const msg = JSON.parse(body);
        const cb = this.pending.get(msg.id);
        if (cb) {
          this.pending.delete(msg.id);
          cb(msg);
        }
      } catch {
        /* ignore malformed frame */
      }
    }
  }

  // ---- Audit tailing --------------------------------------------------------

  private startAuditTail() {
    const file = this.auditFile();
    if (!file) {
      return;
    }
    const dir = path.dirname(file);
    try {
      this.auditOffset = fs.existsSync(file) ? fs.statSync(file).size : 0;
    } catch {
      this.auditOffset = 0;
    }
    try {
      this.auditWatcher = fs.watch(dir, (_event, filename) => {
        if (filename && path.basename(file) === filename.toString()) {
          this.drainAudit(file);
        }
      });
    } catch {
      /* best effort */
    }
  }

  private drainAudit(file: string) {
    let size = 0;
    try {
      size = fs.statSync(file).size;
    } catch {
      return;
    }
    if (size <= this.auditOffset) {
      this.auditOffset = Math.min(this.auditOffset, size);
      return;
    }
    const stream = fs.createReadStream(file, { start: this.auditOffset, end: size });
    let buf = "";
    stream.on("data", (d) => (buf += d.toString()));
    stream.on("end", () => {
      this.auditOffset = size;
      for (const line of buf.split("\n")) {
        const trimmed = line.trim();
        if (!trimmed) {
          continue;
        }
        try {
          const e = JSON.parse(trimmed) as AuditEvent;
          if (e.decision) {
            this._onDecision.fire(e);
          }
        } catch {
          /* skip */
        }
      }
    });
  }

  /** Read the last N decisions already on disk (for first paint). */
  recentDecisions(limit = 50): AuditEvent[] {
    const file = this.auditFile();
    if (!file || !fs.existsSync(file)) {
      return [];
    }
    const out: AuditEvent[] = [];
    try {
      const lines = fs.readFileSync(file, "utf8").split("\n");
      for (const line of lines) {
        const t = line.trim();
        if (!t) {
          continue;
        }
        try {
          const e = JSON.parse(t) as AuditEvent;
          if (e.decision) {
            out.push(e);
          }
        } catch {
          /* skip */
        }
      }
    } catch {
      /* ignore */
    }
    return out.slice(-limit).reverse();
  }

  private log(msg: string) {
    this.output.appendLine(`[aigw] ${msg}`);
    this._onLog.fire(msg);
  }

  dispose() {
    this.stop();
    this._onState.dispose();
    this._onDecision.dispose();
    this._onLog.dispose();
  }
}

export function decisionColor(d: Decision): string {
  return d === "DENY" ? "charts.red" : "charts.green";
}
