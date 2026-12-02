import * as vscode from "vscode";
import * as fs from "fs";
import * as path from "path";
import * as http from "http";
import * as https from "https";
import * as cp from "child_process";

/**
 * Sonar Guard — keeps AI-generated code (Copilot inline, Copilot Chat/Agent,
 * any other assistant) free of SonarQube findings without feeding the rule set
 * to the model and without an LLM feedback loop.
 *
 * Pipeline per changed document (all bounded, no recursion):
 *   1. Track which lines changed (large insertions = AI edits; or on save).
 *   2. Read the findings SonarQube for IDE (Connected Mode → your server's
 *      Quality Profile) publishes as diagnostics. 0 tokens.
 *   3. Apply Sonar's own deterministic quick fixes in one batch. 0 tokens.
 *   4. Optional, toggleable: send ONLY the remaining findings + the affected
 *      code excerpt to a fixer model — local OpenAI-compatible LLM (e.g. GLM)
 *      or the Copilot model — at most `maxLlmAttempts` times (default 1).
 *   5. Report what is left; never loop.
 */

export type FixerMode = "off" | "local" | "copilot";

const SONAR_EXT_ID = "SonarSource.sonarlint-vscode";
export const LOCAL_KEY_SECRET = "aigw.sonarGuard.localLlm.apiKey";
const NON_FIX_TITLE = /deactivate|show issue|details|description|mark .*resolved|resolve issue|learn more|open rule|exclude/i;
const AI_EDIT_MIN_CHARS = 60;
const SETTLE_MS = 400;

interface LineRange {
  start: number;
  end: number;
}

interface GuardSettings {
  enabled: boolean;
  trigger: "aiEdit" | "save" | "both";
  scope: "changedLines" | "file";
  autoQuickFix: boolean;
  fixer: FixerMode;
  maxLlmAttempts: number;
  contextLines: number;
  fullFileMaxLines: number;
  maxRegionsPerFile: number;
  waitForAnalysisMs: number;
  languages: string[];
  localBaseUrl: string;
  localModel: string;
  localExtraBody: Record<string, unknown>;
  localTimeoutMs: number;
  localAuthHeader: AuthHeader;
  localAllowSelfSigned: boolean;
  copilotFamily: string;
}

interface RunReport {
  file: string;
  trigger: string;
  found: number;
  autoFixed: number;
  fixer: FixerMode;
  llmCalls: number;
  llmPromptChars: number;
  remaining: number;
  remainingRules: string[];
  durationMs: number;
}

export class SonarGuard implements vscode.Disposable {
  private readonly disposables: vscode.Disposable[] = [];
  private readonly changed = new Map<string, LineRange[]>();
  private readonly timers = new Map<string, NodeJS.Timeout>();
  private readonly busy = new Set<string>();
  private readonly selfSaving = new Set<string>();
  private readonly lastDocChange = new Map<string, number>();
  private readonly lastDiagChange = new Map<string, number>();
  /** Findings already sent to a fixer model (per file) — never paid for twice. */
  private readonly attempted = new Map<string, Set<string>>();
  private readonly statusBar: vscode.StatusBarItem;
  private readonly log: vscode.OutputChannel;
  private sonarMissingWarned = false;
  private analyzeCmd: string | null | undefined;

  constructor(private readonly context: vscode.ExtensionContext) {
    this.log = vscode.window.createOutputChannel("AIGW Sonar Guard");
    this.statusBar = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Left, 99);
    this.statusBar.command = "aigw.sonarGuard.menu";
    this.disposables.push(this.log, this.statusBar);

    this.disposables.push(
      vscode.workspace.onDidChangeTextDocument((e) => this.onChange(e)),
      vscode.workspace.onDidSaveTextDocument((d) => this.onSave(d)),
      vscode.languages.onDidChangeDiagnostics((e) => {
        const now = Date.now();
        for (const u of e.uris) {
          this.lastDiagChange.set(u.toString(), now);
        }
      }),
      vscode.workspace.onDidCloseTextDocument((d) => {
        this.forget(d.uri.toString());
        this.attempted.delete(d.uri.toString());
      }),
      vscode.workspace.onDidChangeConfiguration((e) => {
        if (e.affectsConfiguration("aigw.sonarGuard")) {
          this.renderStatus();
        }
      })
    );

    // Files written outside an editor buffer (Copilot Agent creating a file,
    // CLI agents like Claude Code / Copilot CLI, codegen): pick them up from disk.
    const watcher = vscode.workspace.createFileSystemWatcher("**/*.{java,ts,tsx,js,jsx,mjs,cjs}");
    this.disposables.push(
      watcher,
      watcher.onDidCreate((u) => this.onDiskWrite(u, "created")),
      watcher.onDidChange((u) => this.onDiskWrite(u, "changed"))
    );
    this.log.appendLine(`[ready] Sonar Guard ${this.settings().enabled ? "on" : "off"} — fixer=${this.settings().fixer}`);
    this.renderStatus();
  }

  // ---------------------------------------------------------------- settings

  settings(): GuardSettings {
    const c = vscode.workspace.getConfiguration("aigw.sonarGuard");
    return {
      enabled: c.get("enabled", true),
      trigger: c.get("trigger", "both"),
      scope: c.get("scope", "changedLines"),
      autoQuickFix: c.get("autoQuickFix", true),
      fixer: c.get<FixerMode>("fixer", "off"),
      maxLlmAttempts: Math.max(0, Math.min(2, c.get("maxLlmAttempts", 1))),
      contextLines: c.get("contextLines", 15),
      fullFileMaxLines: c.get("fullFileMaxLines", 120),
      maxRegionsPerFile: c.get("maxRegionsPerFile", 3),
      waitForAnalysisMs: c.get("waitForAnalysisMs", 10000),
      languages: c.get("languages", ["java", "typescript", "typescriptreact", "javascript", "javascriptreact"]),
      localBaseUrl: normalizeBaseUrl(c.get("localLlm.baseUrl", "http://localhost:8000/v1")),
      localModel: c.get("localLlm.model", "glm-5.3"),
      localExtraBody: c.get("localLlm.extraBody", {}),
      localTimeoutMs: c.get("localLlm.timeoutMs", 60000),
      localAuthHeader: c.get<AuthHeader>("localLlm.authHeader", "bearer"),
      localAllowSelfSigned: c.get("localLlm.allowSelfSignedCert", false),
      copilotFamily: c.get("copilot.modelFamily", ""),
    };
  }

  async update(key: string, value: unknown) {
    await vscode.workspace
      .getConfiguration("aigw.sonarGuard")
      .update(key, value, vscode.workspace.workspaceFolders ? vscode.ConfigurationTarget.Workspace : vscode.ConfigurationTarget.Global);
  }

  async setLocalApiKey() {
    const key = await vscode.window.showInputBox({
      title: "Local LLM API key (stored in VS Code secret storage)",
      password: true,
      ignoreFocusOut: true,
      placeHolder: "leave empty to clear",
    });
    if (key === undefined) {
      return;
    }
    if (key) {
      await this.context.secrets.store(LOCAL_KEY_SECRET, key);
    } else {
      await this.context.secrets.delete(LOCAL_KEY_SECRET);
    }
    vscode.window.showInformationMessage(`AIGW Sonar Guard: local LLM API key ${key ? "saved" : "cleared"}.`);
  }

  /** Tests the saved local LLM settings + stored key; used by the command and status-bar menu. */
  async testLocalConnection(): Promise<{ ok: boolean; text: string }> {
    const s = this.settings();
    const r = await vscode.window.withProgress(
      { location: vscode.ProgressLocation.Notification, title: "AIGW: testing local LLM connection…" },
      async () =>
        testLocalLlm({
          baseUrl: s.localBaseUrl,
          model: s.localModel,
          apiKey: (await this.context.secrets.get(LOCAL_KEY_SECRET)) ?? "",
          authHeader: s.localAuthHeader,
          allowSelfSigned: s.localAllowSelfSigned,
          extraBody: s.localExtraBody,
        })
    );
    this.log.appendLine(`[test] local LLM ${r.ok ? "OK" : "FAILED"}: ${r.text}`);
    if (r.ok) {
      vscode.window.showInformationMessage(`AIGW Sonar Guard: ${r.text}`);
    } else {
      vscode.window.showErrorMessage(`AIGW Sonar Guard: ${r.text}`);
    }
    return r;
  }

  // ------------------------------------------------------------- UI helpers

  renderStatus(text?: string, tooltip?: string) {
    const s = this.settings();
    if (!s.enabled) {
      this.statusBar.text = "$(circle-slash) Sonar Guard: off";
      this.statusBar.tooltip = "AIGW Sonar Guard is disabled. Click to configure.";
    } else {
      const fixer = s.fixer === "off" ? "quick-fix only" : s.fixer === "local" ? "local LLM" : "Copilot";
      this.statusBar.text = text ?? `$(shield) Sonar Guard`;
      this.statusBar.tooltip = tooltip ?? `AIGW Sonar Guard — on (${fixer}). Click for options.`;
    }
    this.statusBar.show();
  }

  async showMenu() {
    const s = this.settings();
    const items: (vscode.QuickPickItem & { id: string })[] = [
      { id: "toggle", label: s.enabled ? "$(circle-slash) Disable Sonar Guard" : "$(check) Enable Sonar Guard" },
      { id: "fixer", label: "$(tools) Remaining findings fixer…", description: s.fixer },
      { id: "check", label: "$(search) Check current file now" },
      { id: "key", label: "$(key) Set local LLM API key" },
      { id: "test", label: "$(debug-disconnect) Test local LLM connection" },
      { id: "bind", label: "$(plug) Bind SonarQube for IDE to the AIGW Sonar connection" },
      { id: "log", label: "$(output) Show Sonar Guard log" },
    ];
    const pick = await vscode.window.showQuickPick(items, { title: "AIGW Sonar Guard" });
    switch (pick?.id) {
      case "toggle":
        await this.update("enabled", !s.enabled);
        break;
      case "fixer":
        await this.pickFixer();
        break;
      case "check":
        await this.checkActiveEditor();
        break;
      case "key":
        await this.setLocalApiKey();
        break;
      case "test":
        await this.testLocalConnection();
        break;
      case "bind":
        await vscode.commands.executeCommand("aigw.sonarGuard.bindSonarLint");
        break;
      case "log":
        this.log.show(true);
        break;
    }
  }

  async pickFixer() {
    const items: (vscode.QuickPickItem & { id: FixerMode })[] = [
      { id: "off", label: "Off", description: "Only Sonar quick fixes (0 tokens); remaining findings are reported" },
      { id: "local", label: "Local LLM", description: "Your OpenAI-compatible endpoint (e.g. GLM 5.3) fixes what is left" },
      { id: "copilot", label: "Copilot model", description: "The Copilot language model fixes what is left (uses Copilot quota)" },
    ];
    const pick = await vscode.window.showQuickPick(items, { title: "Who fixes findings that Sonar quick fixes cannot?" });
    if (pick) {
      await this.update("fixer", pick.id);
    }
  }

  // ---------------------------------------------------------- change tracking

  private applies(doc: vscode.TextDocument): boolean {
    const s = this.settings();
    return s.enabled && doc.uri.scheme === "file" && s.languages.includes(doc.languageId);
  }

  private onChange(e: vscode.TextDocumentChangeEvent) {
    if (!e.contentChanges.length || !this.applies(e.document)) {
      return;
    }
    const key = e.document.uri.toString();
    this.lastDocChange.set(key, Date.now());
    const ranges = this.changed.get(key) ?? [];
    let aiLike = false;
    let inserted = 0;
    // Process bottom-up so earlier changes don't shift later coordinates.
    const changes = [...e.contentChanges].sort((a, b) => b.range.start.compareTo(a.range.start));
    for (const ch of changes) {
      const start = ch.range.start.line;
      const oldEnd = ch.range.end.line;
      const newLines = (ch.text.match(/\n/g) ?? []).length;
      const delta = newLines - (oldEnd - start);
      for (const r of ranges) {
        if (r.start > oldEnd) {
          r.start += delta;
          r.end += delta;
        } else if (r.end >= start) {
          r.end = Math.max(r.end + delta, start + newLines);
        }
      }
      ranges.push({ start, end: start + newLines });
      inserted += ch.text.length;
      if (isMachineInsertion(ch.text)) {
        aiLike = true;
      }
    }
    // Copilot Agent/Edits apply a diff as several small changes in one event.
    if (e.contentChanges.length > 1 && inserted >= AI_EDIT_MIN_CHARS) {
      aiLike = true;
    }
    this.changed.set(key, mergeRanges(ranges));

    const s = this.settings();
    if (aiLike && (s.trigger === "aiEdit" || s.trigger === "both") && !this.busy.has(key)) {
      if (!this.timers.has(key)) {
        this.log.appendLine(`[trigger] ${vscode.workspace.asRelativePath(e.document.uri)}: AI-like edit detected`);
      }
      this.schedule(e.document, "ai-edit", 1500);
    }
  }

  private async onSave(doc: vscode.TextDocument) {
    const key = doc.uri.toString();
    if (this.selfSaving.has(key)) {
      this.selfSaving.delete(key);
      return;
    }
    const s = this.settings();
    if (!this.applies(doc) || !(s.trigger === "save" || s.trigger === "both") || this.busy.has(key)) {
      return;
    }
    if (s.scope === "changedLines" && !this.changed.get(key)?.length) {
      // No edits seen in this session (e.g. Copilot applied them before we
      // tracked, or "Keep" saved them): fall back to what git says changed.
      const ranges = await gitChangedLines(doc);
      if (!ranges?.length) {
        return;
      }
      this.changed.set(key, ranges);
    }
    this.log.appendLine(`[trigger] ${vscode.workspace.asRelativePath(doc.uri)}: saved`);
    this.schedule(doc, "save", 300);
  }

  /** A file changed on disk while not open in an editor buffer. */
  private async onDiskWrite(uri: vscode.Uri, kind: "created" | "changed") {
    const key = uri.toString();
    if (
      /[\\/](node_modules|dist|build|out|target|\.git|\.aigw)[\\/]/.test(uri.fsPath) ||
      this.busy.has(key) ||
      this.selfSaving.has(key) ||
      vscode.workspace.textDocuments.some((d) => d.uri.toString() === key) // open docs → onChange/onSave
    ) {
      return;
    }
    const s = this.settings();
    if (!s.enabled || !(s.trigger === "aiEdit" || s.trigger === "both")) {
      return;
    }
    let doc: vscode.TextDocument;
    try {
      doc = await vscode.workspace.openTextDocument(uri);
    } catch {
      return;
    }
    if (!this.applies(doc)) {
      return;
    }
    const ranges = await gitChangedLines(doc);
    if (ranges && !ranges.length) {
      return; // file matches HEAD
    }
    this.changed.set(key, ranges ?? [{ start: 0, end: doc.lineCount - 1 }]);
    this.lastDocChange.set(key, Date.now());
    this.log.appendLine(`[trigger] ${vscode.workspace.asRelativePath(uri)}: ${kind} on disk`);
    this.schedule(doc, `disk-${kind}`, 1500);
  }

  private schedule(doc: vscode.TextDocument, trigger: string, delay: number) {
    const key = doc.uri.toString();
    const t = this.timers.get(key);
    if (t) {
      clearTimeout(t);
    }
    this.timers.set(
      key,
      setTimeout(() => {
        this.timers.delete(key);
        // Still being edited (e.g. Copilot streaming)? wait for idle.
        const idle = Date.now() - (this.lastDocChange.get(key) ?? 0);
        if (idle < delay) {
          this.schedule(doc, trigger, delay);
          return;
        }
        void this.process(doc, trigger, false);
      }, delay)
    );
  }

  private forget(key: string) {
    this.changed.delete(key);
    const t = this.timers.get(key);
    if (t) {
      clearTimeout(t);
    }
    this.timers.delete(key);
  }

  async checkActiveEditor() {
    const doc = vscode.window.activeTextEditor?.document;
    if (!doc) {
      vscode.window.showInformationMessage("AIGW Sonar Guard: open a file first.");
      return;
    }
    await this.process(doc, "manual", true);
  }

  // --------------------------------------------------------------- pipeline

  private async process(doc: vscode.TextDocument, trigger: string, wholeFile: boolean) {
    const key = doc.uri.toString();
    if (this.busy.has(key)) {
      return;
    }
    if (!this.ensureSonarInstalled()) {
      return;
    }
    const s = this.settings();
    const started = Date.now();
    const rel = vscode.workspace.asRelativePath(doc.uri);
    this.busy.add(key);
    this.renderStatus("$(sync~spin) Sonar Guard: analyzing", `Analyzing ${rel}`);
    const report: RunReport = {
      file: rel,
      trigger,
      found: 0,
      autoFixed: 0,
      fixer: s.fixer,
      llmCalls: 0,
      llmPromptChars: 0,
      remaining: 0,
      remainingRules: [],
      durationMs: 0,
    };
    try {
      const inScope = (d: vscode.Diagnostic) =>
        wholeFile || s.scope === "file" || intersects(d.range, this.changed.get(key) ?? []);

      await this.analyze(doc, s, false);
      let issues = sonarDiagnostics(doc.uri).filter(inScope);
      report.found = issues.length;

      // Step 3: deterministic Sonar quick fixes (single batch + one re-check).
      if (issues.length && s.autoQuickFix) {
        const applied = await this.applyQuickFixes(doc, issues);
        if (applied > 0) {
          await this.analyze(doc, s, true);
          issues = sonarDiagnostics(doc.uri).filter(inScope);
          report.autoFixed = Math.max(0, report.found - issues.length);
        }
      }

      // Step 4: optional, bounded LLM fix of what is left.
      for (let attempt = 0; issues.length && s.fixer !== "off" && attempt < s.maxLlmAttempts; attempt++) {
        const r = await this.llmFix(doc, issues, s);
        report.llmCalls += r.calls;
        report.llmPromptChars += r.promptChars;
        if (!r.changed) {
          break;
        }
        await this.analyze(doc, s, true);
        issues = sonarDiagnostics(doc.uri).filter(inScope);
      }

      report.remaining = issues.length;
      report.remainingRules = [...new Set(issues.map(ruleKey))];

      if ((trigger === "save" || trigger.startsWith("disk-")) && doc.isDirty && (report.autoFixed > 0 || report.llmCalls > 0)) {
        this.selfSaving.add(key);
        await doc.save();
      }
    } catch (e: any) {
      this.log.appendLine(`[error] ${rel}: ${e?.message ?? e}`);
    } finally {
      this.busy.delete(key);
      this.changed.delete(key);
      report.durationMs = Date.now() - started;
      this.finish(report);
    }
  }

  private finish(r: RunReport) {
    const fixed = r.found - r.remaining;
    this.log.appendLine(
      `[${new Date().toISOString()}] ${r.file} (${r.trigger}) found=${r.found} quickFixed=${r.autoFixed} ` +
        `fixer=${r.fixer} llmCalls=${r.llmCalls} promptChars=${r.llmPromptChars} remaining=${r.remaining}` +
        (r.remainingRules.length ? ` rules=${r.remainingRules.join(",")}` : "") +
        ` ${r.durationMs}ms`
    );
    this.audit(r);
    if (r.remaining > 0) {
      this.renderStatus(
        `$(warning) Sonar Guard: ${r.remaining}`,
        `${r.file}: ${r.remaining} Sonar finding(s) left (${r.remainingRules.join(", ")}). Click for options.`
      );
      if (r.trigger === "manual") {
        vscode.window.showWarningMessage(
          `AIGW Sonar Guard: ${r.remaining} finding(s) left in ${r.file} (${r.remainingRules.join(", ")}).`
        );
      }
    } else {
      this.renderStatus(
        r.found ? `$(check) Sonar Guard: ${fixed} fixed` : "$(check) Sonar Guard",
        `${r.file}: no Sonar findings in changed code.`
      );
      if (r.trigger === "manual") {
        vscode.window.showInformationMessage(
          r.found ? `AIGW Sonar Guard: fixed ${fixed} finding(s) in ${r.file}.` : `AIGW Sonar Guard: ${r.file} is clean.`
        );
      }
    }
  }

  private audit(r: RunReport) {
    const root = vscode.workspace.workspaceFolders?.[0]?.uri.fsPath;
    if (!root) {
      return;
    }
    try {
      const dir = path.join(root, ".aigw");
      fs.mkdirSync(dir, { recursive: true });
      fs.appendFileSync(path.join(dir, "sonar-guard.jsonl"), JSON.stringify({ ts: new Date().toISOString(), ...r }) + "\n");
    } catch {
      /* best effort */
    }
  }

  /**
   * Makes sure SonarQube for IDE has analyzed the current content: waits for
   * its automatic analysis, and if that does not arrive in a few seconds,
   * runs its "Analyze current file" command (active editor only) and waits again.
   */
  private async analyze(doc: vscode.TextDocument, s: GuardSettings, afterOwnEdit: boolean): Promise<void> {
    const natural = Math.min(4000, s.waitForAnalysisMs);
    if (await this.waitForAnalysis(doc.uri, natural, afterOwnEdit)) {
      return;
    }
    const cmd = await this.findAnalyzeCommand();
    const active = vscode.window.activeTextEditor?.document.uri.toString() === doc.uri.toString();
    if (!cmd || !active) {
      this.log.appendLine(
        `[wait] no fresh Sonar analysis for ${vscode.workspace.asRelativePath(doc.uri)} after ${natural} ms` +
          (cmd ? " (file not in the active editor, cannot force)" : " (analyze command not found)")
      );
      return;
    }
    const waiting = this.waitForAnalysis(doc.uri, s.waitForAnalysisMs, true);
    try {
      await vscode.commands.executeCommand(cmd);
    } catch (e: any) {
      this.log.appendLine(`[wait] ${cmd} failed: ${e?.message ?? e}`);
    }
    if (!(await waiting)) {
      this.log.appendLine(`[wait] Sonar did not publish results within ${s.waitForAnalysisMs} ms`);
    }
  }

  private async findAnalyzeCommand(): Promise<string | null> {
    if (this.analyzeCmd !== undefined) {
      return this.analyzeCmd;
    }
    const all = await vscode.commands.getCommands(true);
    this.analyzeCmd =
      all.find((c) => /^sonarlint\./i.test(c) && /analy[sz]e/i.test(c) && /(open|current)/i.test(c) && /file/i.test(c)) ??
      null;
    this.log.appendLine(`[init] Sonar analyze command: ${this.analyzeCmd ?? "not found"}`);
    return this.analyzeCmd;
  }

  /** Resolves true when SonarQube for IDE (re)published diagnostics for the file, false on timeout. */
  private waitForAnalysis(uri: vscode.Uri, timeoutMs: number, forceFresh = false): Promise<boolean> {
    const key = uri.toString();
    const since = forceFresh ? Date.now() : this.lastDocChange.get(key) ?? 0;
    // Fresh diagnostics already published after the last edit (or no edit seen
    // since activation, e.g. a manual check) → just let them settle.
    if (!forceFresh && (since === 0 || (this.lastDiagChange.get(key) ?? 0) > since)) {
      return delay(SETTLE_MS).then(() => true);
    }
    return new Promise((resolve) => {
      let done = false;
      const finish = (fresh: boolean) => {
        if (done) {
          return;
        }
        done = true;
        sub.dispose();
        clearTimeout(timer);
        setTimeout(() => resolve(fresh), SETTLE_MS);
      };
      const sub = vscode.languages.onDidChangeDiagnostics((e) => {
        if (e.uris.some((u) => u.toString() === key)) {
          finish(true);
        }
      });
      const timer = setTimeout(() => finish(false), timeoutMs);
    });
  }

  /** Applies Sonar's own quick fixes for the given issues as ONE non-overlapping batch. */
  private async applyQuickFixes(doc: vscode.TextDocument, issues: vscode.Diagnostic[]): Promise<number> {
    const version = doc.version;
    const accepted: vscode.TextEdit[] = [];
    let count = 0;
    for (const d of issues) {
      let actions: (vscode.CodeAction | vscode.Command)[] | undefined;
      try {
        actions = await vscode.commands.executeCommand<(vscode.CodeAction | vscode.Command)[]>(
          "vscode.executeCodeActionProvider",
          doc.uri,
          d.range,
          vscode.CodeActionKind.QuickFix.value
        );
      } catch {
        continue;
      }
      const fix = (actions ?? [])
        .filter((a): a is vscode.CodeAction => !!(a as vscode.CodeAction).edit)
        .filter((a) => !NON_FIX_TITLE.test(a.title))
        .filter((a) => !a.diagnostics?.length || a.diagnostics.some((x) => sameIssue(x, d)))
        .filter((a) => /sonar/i.test(a.title) || a.diagnostics?.some(isSonar))
        .sort((a, b) => Number(!!b.isPreferred) - Number(!!a.isPreferred))[0];
      if (!fix?.edit) {
        continue;
      }
      const entries = fix.edit.entries();
      if (entries.length !== 1 || entries[0][0].toString() !== doc.uri.toString()) {
        continue; // only single-file, text-only fixes
      }
      const edits = entries[0][1];
      if (edits.some((e) => accepted.some((a) => overlaps(a.range, e.range)))) {
        continue; // will be picked up by Sonar on the next natural run
      }
      accepted.push(...edits);
      count++;
    }
    if (!accepted.length || doc.version !== version) {
      return 0;
    }
    const we = new vscode.WorkspaceEdit();
    we.set(doc.uri, accepted);
    const ok = await vscode.workspace.applyEdit(we);
    return ok ? count : 0;
  }

  // -------------------------------------------------------------- LLM fixer

  private async llmFix(
    doc: vscode.TextDocument,
    issues: vscode.Diagnostic[],
    s: GuardSettings
  ): Promise<{ changed: boolean; calls: number; promptChars: number }> {
    // Never pay twice for the same finding (same rule on the same line text).
    const key = doc.uri.toString();
    const seen = this.attempted.get(key) ?? new Set<string>();
    const fresh = issues.filter((d) => !seen.has(issueFingerprint(doc, d)));
    if (!fresh.length) {
      this.log.appendLine(`[skip] ${issues.length} finding(s) already sent to the fixer once; not retrying.`);
      return { changed: false, calls: 0, promptChars: 0 };
    }
    for (const d of fresh) {
      seen.add(issueFingerprint(doc, d));
    }
    if (seen.size > 500) {
      seen.clear();
    }
    this.attempted.set(key, seen);
    issues = fresh;
    const version = doc.version;
    const regions =
      doc.lineCount <= s.fullFileMaxLines
        ? [{ start: 0, end: doc.lineCount - 1 }]
        : mergeRanges(
            issues.map((d) => ({
              start: Math.max(0, d.range.start.line - s.contextLines),
              end: Math.min(doc.lineCount - 1, d.range.end.line + s.contextLines),
            }))
          ).slice(0, s.maxRegionsPerFile);

    const replacements: { range: vscode.Range; text: string }[] = [];
    let calls = 0;
    let promptChars = 0;
    const cts = new vscode.CancellationTokenSource();
    try {
      for (const reg of regions) {
        const regIssues = issues.filter((d) => d.range.start.line >= reg.start && d.range.start.line <= reg.end);
        if (!regIssues.length) {
          continue;
        }
        const range = new vscode.Range(reg.start, 0, reg.end, doc.lineAt(reg.end).text.length);
        const original = doc.getText(range);
        const prompt = buildPrompt(doc, reg, regIssues, original);
        promptChars += prompt.length;
        calls++;
        this.renderStatus(
          `$(sync~spin) Sonar Guard: ${s.fixer === "local" ? "local LLM" : "Copilot"} fixing ${regIssues.length}`,
          "Fixing findings Sonar quick fixes could not resolve"
        );
        const raw = s.fixer === "local" ? await this.callLocal(prompt, s) : await this.callCopilot(prompt, s, cts.token);
        const code = extractCode(raw);
        if (!plausibleReplacement(original, code)) {
          this.log.appendLine(`[skip] fixer output for ${vscode.workspace.asRelativePath(doc.uri)} L${reg.start + 1}-${reg.end + 1} rejected (empty/truncated).`);
          continue;
        }
        if (code !== original) {
          replacements.push({ range, text: code });
        }
      }
    } catch (e: any) {
      const why =
        s.fixer === "local"
          ? explainLlmError(e, {
              baseUrl: s.localBaseUrl,
              model: s.localModel,
              apiKey: "",
              authHeader: s.localAuthHeader,
              allowSelfSigned: s.localAllowSelfSigned,
            })
          : e?.message ?? String(e);
      this.log.appendLine(`[fixer:${s.fixer}] ${why}`);
      vscode.window.showWarningMessage(`AIGW Sonar Guard: ${s.fixer} fixer unavailable — ${why}`);
    } finally {
      cts.dispose();
    }

    if (!replacements.length) {
      return { changed: false, calls, promptChars };
    }
    if (doc.version !== version) {
      this.log.appendLine("[skip] document changed while the fixer was running; fix discarded.");
      return { changed: false, calls, promptChars };
    }
    const we = new vscode.WorkspaceEdit();
    for (const r of replacements) {
      we.replace(doc.uri, r.range, r.text);
    }
    const ok = await vscode.workspace.applyEdit(we);
    return { changed: ok, calls, promptChars };
  }

  private async callLocal(prompt: string, s: GuardSettings): Promise<string> {
    const conn: LocalLlmConnection = {
      baseUrl: s.localBaseUrl,
      model: s.localModel,
      apiKey: (await this.context.secrets.get(LOCAL_KEY_SECRET)) ?? "",
      authHeader: s.localAuthHeader,
      allowSelfSigned: s.localAllowSelfSigned,
      extraBody: s.localExtraBody,
      timeoutMs: s.localTimeoutMs,
    };
    const j = await chatCompletion(conn, [
      { role: "system", content: SYSTEM_PROMPT },
      { role: "user", content: prompt },
    ]);
    return String(j?.choices?.[0]?.message?.content ?? "");
  }

  private async callCopilot(prompt: string, s: GuardSettings, token: vscode.CancellationToken): Promise<string> {
    const selector: vscode.LanguageModelChatSelector = { vendor: "copilot" };
    if (s.copilotFamily) {
      selector.family = s.copilotFamily;
    }
    const [model] = await vscode.lm.selectChatModels(selector);
    if (!model) {
      throw new Error(`no Copilot model available${s.copilotFamily ? ` for family "${s.copilotFamily}"` : ""}`);
    }
    const res = await model.sendRequest(
      [vscode.LanguageModelChatMessage.User(`${SYSTEM_PROMPT}\n\n${prompt}`)],
      { justification: "AIGW Sonar Guard fixes SonarQube findings left in AI-generated code." },
      token
    );
    let out = "";
    for await (const chunk of res.text) {
      out += chunk;
    }
    return out;
  }

  // ---------------------------------------------------------------- prereqs

  private ensureSonarInstalled(): boolean {
    if (vscode.extensions.getExtension(SONAR_EXT_ID)) {
      return true;
    }
    if (!this.sonarMissingWarned) {
      this.sonarMissingWarned = true;
      void vscode.window
        .showWarningMessage(
          "AIGW Sonar Guard needs the SonarQube for IDE extension (Connected Mode) to analyze code with your Quality Profile.",
          "Install"
        )
        .then((c) => {
          if (c === "Install") {
            void vscode.commands.executeCommand("workbench.extensions.installExtension", SONAR_EXT_ID);
          }
        });
    }
    this.renderStatus("$(error) Sonar Guard: SonarQube for IDE missing", "Install SonarQube for IDE (SonarSource.sonarlint-vscode).");
    return false;
  }

  dispose() {
    for (const t of this.timers.values()) {
      clearTimeout(t);
    }
    for (const d of this.disposables) {
      d.dispose();
    }
  }
}

// ------------------------------------------------------------------ helpers

const SYSTEM_PROMPT =
  "You fix SonarQube findings in source code. Change only what is needed to resolve the listed findings. " +
  "Preserve behavior, public API, names, indentation and formatting. Do not add explanations or comments. " +
  "Reply with ONLY the corrected code of the given excerpt inside one fenced code block.";

function buildPrompt(doc: vscode.TextDocument, reg: LineRange, issues: vscode.Diagnostic[], code: string): string {
  const lang = doc.languageId;
  const list = issues
    .map((d) => `- line ${d.range.start.line + 1} [${ruleKey(d)}] ${d.message.replace(/\s+/g, " ").trim()}`)
    .join("\n");
  return (
    `File: ${vscode.workspace.asRelativePath(doc.uri)} (${lang}). Excerpt = lines ${reg.start + 1}-${reg.end + 1}.\n` +
    `Findings:\n${list}\n\n` +
    "Return the full corrected excerpt (same line span), nothing else.\n" +
    "```" + lang + "\n" + code + "\n```"
  );
}

function extractCode(raw: string): string {
  const text = raw.replace(/<think>[\s\S]*?<\/think>/gi, "").trim();
  const m = text.match(/```[\w+-]*\n([\s\S]*?)```/);
  return (m ? m[1] : text).replace(/\n$/, "");
}

function plausibleReplacement(original: string, code: string): boolean {
  if (!code.trim()) {
    return false;
  }
  const o = original.split("\n").length;
  const n = code.split("\n").length;
  return !(o >= 10 && n < o * 0.5);
}

/**
 * True when a single change could not have come from keystrokes: a long
 * insertion, or inserted text containing a line break plus real content
 * (pressing Enter only adds whitespace).
 */
function isMachineInsertion(text: string): boolean {
  if (text.length >= AI_EDIT_MIN_CHARS) {
    return true;
  }
  return text.includes("\n") && /\S/.test(text) && text.trim().length >= 8;
}

function issueFingerprint(doc: vscode.TextDocument, d: vscode.Diagnostic): string {
  const line = d.range.start.line < doc.lineCount ? doc.lineAt(d.range.start.line).text.trim() : "";
  return `${ruleKey(d)}|${line}`;
}

/**
 * Lines changed vs git HEAD (staged + unstaged). Untracked file → whole file.
 * Returns undefined when git is unavailable or the folder is not a repository.
 */
function gitChangedLines(doc: vscode.TextDocument): Promise<LineRange[] | undefined> {
  const file = doc.uri.fsPath;
  const cwd = vscode.workspace.getWorkspaceFolder(doc.uri)?.uri.fsPath ?? path.dirname(file);
  const run = (args: string[]) =>
    new Promise<{ code: number; out: string }>((resolve) => {
      cp.execFile("git", args, { cwd, maxBuffer: 8 * 1024 * 1024, timeout: 5000 }, (err, stdout) => {
        resolve({ code: err ? (typeof (err as any).code === "number" ? (err as any).code : 1) : 0, out: String(stdout ?? "") });
      });
    });
  return (async () => {
    const tracked = await run(["ls-files", "--error-unmatch", "--", file]);
    if (tracked.code !== 0) {
      const inRepo = await run(["rev-parse", "--is-inside-work-tree"]);
      return inRepo.code === 0 ? [{ start: 0, end: Math.max(0, doc.lineCount - 1) }] : undefined;
    }
    const diff = await run(["diff", "--no-color", "--no-ext-diff", "-U0", "HEAD", "--", file]);
    if (diff.code !== 0) {
      return undefined;
    }
    const ranges: LineRange[] = [];
    for (const m of diff.out.matchAll(/^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@/gm)) {
      const start = Math.max(0, Number(m[1]) - 1);
      const count = m[2] === undefined ? 1 : Number(m[2]);
      ranges.push({ start, end: start + Math.max(0, count - 1) });
    }
    return mergeRanges(ranges);
  })();
}

function isSonar(d: vscode.Diagnostic): boolean {
  return /sonar/i.test(d.source ?? "");
}

function sonarDiagnostics(uri: vscode.Uri): vscode.Diagnostic[] {
  return vscode.languages.getDiagnostics(uri).filter(isSonar);
}

function ruleKey(d: vscode.Diagnostic): string {
  const c = d.code;
  if (c === undefined) {
    return "sonar";
  }
  return typeof c === "object" ? String(c.value) : String(c);
}

function sameIssue(a: vscode.Diagnostic, b: vscode.Diagnostic): boolean {
  return ruleKey(a) === ruleKey(b) && a.range.isEqual(b.range);
}

function intersects(r: vscode.Range, ranges: LineRange[]): boolean {
  return ranges.some((x) => r.start.line <= x.end + 1 && r.end.line >= x.start - 1);
}

function overlaps(a: vscode.Range, b: vscode.Range): boolean {
  return !!a.intersection(b) || a.start.line === b.start.line;
}

function mergeRanges(ranges: LineRange[]): LineRange[] {
  const sorted = ranges.filter((r) => r.end >= r.start).sort((a, b) => a.start - b.start);
  const out: LineRange[] = [];
  for (const r of sorted) {
    const last = out[out.length - 1];
    if (last && r.start <= last.end + 1) {
      last.end = Math.max(last.end, r.end);
    } else {
      out.push({ ...r });
    }
  }
  return out;
}

function delay(ms: number) {
  return new Promise<void>((r) => setTimeout(r, ms));
}

// ------------------------------------------------------- local LLM transport

export type AuthHeader = "bearer" | "api-key" | "x-api-key" | "none";

export interface LocalLlmConnection {
  baseUrl: string;
  model: string;
  apiKey: string;
  authHeader: AuthHeader;
  allowSelfSigned: boolean;
  extraBody?: Record<string, unknown>;
  timeoutMs?: number;
}

/** Accepts ".../v1", ".../v1/", or a pasted ".../v1/chat/completions". */
export function normalizeBaseUrl(u: string): string {
  return String(u ?? "")
    .trim()
    .replace(/\/+$/, "")
    .replace(/\/chat\/completions$/i, "")
    .replace(/\/models$/i, "");
}

class HttpError extends Error {
  constructor(public readonly status: number, public readonly body: string) {
    super(`HTTP ${status}${body ? `: ${body.slice(0, 200)}` : ""}`);
  }
}

function authHeaders(c: LocalLlmConnection): Record<string, string> {
  if (!c.apiKey || c.authHeader === "none") {
    return {};
  }
  if (c.authHeader === "api-key") {
    return { "api-key": c.apiKey };
  }
  if (c.authHeader === "x-api-key") {
    return { "x-api-key": c.apiKey };
  }
  return { Authorization: `Bearer ${c.apiKey}` };
}

/** Small JSON-over-HTTP(S) client (node http/https so self-signed certs can be allowed). */
function httpJson(c: LocalLlmConnection, method: "GET" | "POST", p: string, body?: unknown): Promise<any> {
  return new Promise((resolve, reject) => {
    let u: URL;
    try {
      u = new URL(`${normalizeBaseUrl(c.baseUrl)}${p}`);
    } catch {
      reject(new Error(`invalid base URL "${c.baseUrl}"`));
      return;
    }
    const payload = body === undefined ? undefined : Buffer.from(JSON.stringify(body));
    const isHttps = u.protocol === "https:";
    const req = (isHttps ? https : http).request(
      u,
      {
        method,
        timeout: c.timeoutMs ?? 60000,
        headers: {
          Accept: "application/json",
          ...(payload ? { "Content-Type": "application/json", "Content-Length": String(payload.length) } : {}),
          ...authHeaders(c),
        },
        ...(isHttps && c.allowSelfSigned ? { rejectUnauthorized: false } : {}),
      },
      (res) => {
        let data = "";
        res.setEncoding("utf8");
        res.on("data", (d) => (data += d));
        res.on("end", () => {
          const status = res.statusCode ?? 0;
          if (status < 200 || status >= 300) {
            reject(new HttpError(status, data.replace(/\s+/g, " ").trim()));
            return;
          }
          try {
            resolve(data ? JSON.parse(data) : {});
          } catch {
            reject(new Error(`response is not JSON: ${data.slice(0, 120)}`));
          }
        });
      }
    );
    req.on("timeout", () => req.destroy(new Error(`timeout after ${c.timeoutMs ?? 60000} ms`)));
    req.on("error", reject);
    if (payload) {
      req.write(payload);
    }
    req.end();
  });
}

export function chatCompletion(
  c: LocalLlmConnection,
  messages: { role: string; content: string }[],
  extra: Record<string, unknown> = {}
): Promise<any> {
  return httpJson(c, "POST", "/chat/completions", {
    model: c.model,
    temperature: 0.1,
    messages,
    ...extra,
    ...(c.extraBody ?? {}),
  });
}

/** Turns transport errors into an actionable one-line hint. */
export function explainLlmError(e: any, c: LocalLlmConnection): string {
  const code = e?.code ?? e?.cause?.code ?? "";
  if (e instanceof HttpError) {
    if (e.status === 401 || e.status === 403) {
      return `Authentication failed (HTTP ${e.status}). Check the API key and the auth header type (current: ${c.authHeader}).`;
    }
    if (e.status === 404) {
      return `Endpoint not found (HTTP 404) at ${normalizeBaseUrl(c.baseUrl)}/chat/completions. The base URL usually ends with /v1.`;
    }
    if (e.status === 400 && /model/i.test(e.body)) {
      return `Server rejected the model "${c.model}" (HTTP 400): ${e.body.slice(0, 160)}`;
    }
    return e.message;
  }
  if (code === "ECONNREFUSED") {
    return "Connection refused. Is the LLM server running, and are the host and port correct?";
  }
  if (code === "ENOTFOUND" || code === "EAI_AGAIN") {
    return "Host not found. Check the base URL, or VPN/DNS access to the LLM server.";
  }
  if (/CERT|SELF_SIGNED|UNABLE_TO_VERIFY/i.test(code) || /certificate/i.test(e?.message ?? "")) {
    return `TLS certificate not trusted (${code || e.message}). Enable "Allow self-signed certificate" for an internal CA.`;
  }
  return e?.message ?? String(e);
}

/**
 * Connection test: lists models (when the server supports /models), then
 * sends a tiny chat request so the key, header, model and TLS are all proven.
 */
export async function testLocalLlm(c: LocalLlmConnection): Promise<{ ok: boolean; text: string }> {
  if (!normalizeBaseUrl(c.baseUrl)) {
    return { ok: false, text: "Enter the base URL first." };
  }
  if (!c.model) {
    return { ok: false, text: "Enter the model name first." };
  }
  const conn = { ...c, timeoutMs: Math.min(c.timeoutMs ?? 30000, 30000) };
  let modelNote = "";
  try {
    const list = await httpJson(conn, "GET", "/models");
    const ids: string[] = (list?.data ?? list?.models ?? []).map((m: any) => String(m?.id ?? m?.name ?? m)).filter(Boolean);
    if (ids.length && !ids.includes(c.model)) {
      return { ok: false, text: `Connected, but model "${c.model}" is not served. Available: ${ids.slice(0, 8).join(", ")}` };
    }
  } catch (e: any) {
    if (e instanceof HttpError && (e.status === 401 || e.status === 403)) {
      return { ok: false, text: explainLlmError(e, c) };
    }
    if (!(e instanceof HttpError)) {
      return { ok: false, text: explainLlmError(e, c) };
    }
    modelNote = " (server has no /models list)";
  }
  const t0 = Date.now();
  try {
    const j = await chatCompletion(conn, [{ role: "user", content: "Reply with the single word OK." }], { max_tokens: 64 });
    const reply = String(j?.choices?.[0]?.message?.content ?? "")
      .replace(/<think>[\s\S]*?<\/think>/gi, "")
      .trim()
      .slice(0, 40);
    if (!j?.choices?.length) {
      return { ok: false, text: "Connected, but the response has no 'choices' — is this an OpenAI-compatible endpoint?" };
    }
    return { ok: true, text: `Connected to ${c.model} in ${Date.now() - t0} ms${modelNote}. Reply: "${reply || "(empty)"}"` };
  } catch (e: any) {
    return { ok: false, text: explainLlmError(e, c) };
  }
}

/**
 * Writes SonarQube for IDE Connected Mode settings from .aigw/integrations.json
 * so the IDE analyzes with the server's Quality Profile. The token itself is
 * entered once in SonarQube for IDE (it keeps it in its own secret storage).
 */
export async function bindSonarLint(): Promise<void> {
  const root = vscode.workspace.workspaceFolders?.[0]?.uri.fsPath;
  if (!root) {
    vscode.window.showErrorMessage("AIGW: open a folder first.");
    return;
  }
  let sonar: { url?: string; projectKey?: string } = {};
  try {
    sonar = JSON.parse(fs.readFileSync(path.join(root, ".aigw", "integrations.json"), "utf8"))?.sonar ?? {};
  } catch {
    /* handled below */
  }
  if (!sonar.url || !sonar.projectKey) {
    vscode.window.showErrorMessage("AIGW: save the SonarQube URL and project key in Integrations first.");
    return;
  }
  if (/sonarcloud\.io/i.test(sonar.url)) {
    vscode.window.showInformationMessage(
      "AIGW: for SonarCloud, add the connection from the SonarQube for IDE view (Connected Mode → Add SonarQube Cloud Connection) and bind project " +
        sonar.projectKey +
        "."
    );
    return;
  }
  const connectionId = "aigw";
  const sl = vscode.workspace.getConfiguration("sonarlint");
  const conns: any[] = sl.get("connectedMode.connections.sonarqube") ?? [];
  if (!conns.some((c) => c.connectionId === connectionId || c.serverUrl === sonar.url)) {
    conns.push({ connectionId, serverUrl: sonar.url });
    await sl.update("connectedMode.connections.sonarqube", conns, vscode.ConfigurationTarget.Global);
  }
  const id = conns.find((c) => c.serverUrl === sonar.url)?.connectionId ?? connectionId;
  await sl.update("connectedMode.project", { connectionId: id, projectKey: sonar.projectKey }, vscode.ConfigurationTarget.Workspace);
  const open = "Open SonarQube for IDE";
  const c = await vscode.window.showInformationMessage(
    `AIGW: SonarQube for IDE bound to ${sonar.url} / ${sonar.projectKey}. If prompted, enter your token in the SonarQube for IDE connection (once).`,
    open
  );
  if (c === open) {
    void vscode.commands.executeCommand("workbench.view.extension.SonarLint");
  }
}
