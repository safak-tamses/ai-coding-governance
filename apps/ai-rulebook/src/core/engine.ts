import { applyEdits, modify, parse, type ParseError } from "jsonc-parser";
import { detect } from "./detect";
import {
  AUDIT_LOG,
  CONFIG_PATH,
  STATE_PATH,
  buildOutputs,
  normalizeConfig,
  placeRules,
  tokenReport,
} from "./generate";
import type { Host, WriteRequest } from "./host";
import { deepEqual, hash, normalizeNewlines } from "./text";
import type {
  AuditEntry,
  BlockOutput,
  Detection,
  Layer,
  Output,
  OutputStatus,
  Plan,
  RulebookConfig,
  StateFile,
} from "./types";

export * from "./generate";
export { detect } from "./detect";

const MARK = {
  html: { start: "<!-- >>> ai-rulebook: managed block, edit rules in the AI Rulebook panel -->", end: "<!-- <<< ai-rulebook -->" },
  hash: { start: "# >>> ai-rulebook: managed block", end: "# <<< ai-rulebook" },
};
const BLOCK_RE = /(^|\n)[^\n]*>>> ai-rulebook[^\n]*\n([\s\S]*?)\n[^\n]*<<< ai-rulebook[^\n]*(?=\n|$)/;

export interface Workspace {
  det: Detection;
  cfg: RulebookConfig | null;
  state: StateFile;
}

const emptyState = (): StateFile => ({ version: 1, files: {}, blocks: {} });

export async function loadWorkspace(host: Host): Promise<Workspace> {
  const [det, files] = await Promise.all([detect(host), host.readFiles([CONFIG_PATH, STATE_PATH])]);
  let cfg: RulebookConfig | null = null;
  if (files[CONFIG_PATH] != null) {
    try {
      cfg = normalizeConfig(JSON.parse(files[CONFIG_PATH] as string), det);
    } catch {
      cfg = normalizeConfig({}, det);
    }
  }
  let state = emptyState();
  try {
    if (files[STATE_PATH]) state = { ...emptyState(), ...JSON.parse(files[STATE_PATH] as string) };
  } catch {
    /* rebuilt on next apply */
  }
  return { det, cfg, state };
}

export async function saveConfig(host: Host, cfg: RulebookConfig): Promise<void> {
  await host.writeFiles([{ path: CONFIG_PATH, content: `${JSON.stringify(cfg, null, 2)}\n` }]);
}

function extractBlock(text: string): string | null {
  const m = BLOCK_RE.exec(normalizeNewlines(text));
  return m ? m[2].trim() : null;
}

function renderBlock(o: Pick<BlockOutput, "style" | "content">): string {
  const m = MARK[o.style];
  return `${m.start}\n${o.content.trim()}\n${m.end}`;
}

function upsertBlock(current: string | null, o: BlockOutput): string {
  const block = renderBlock(o);
  if (current == null || !current.trim()) return `${o.newFilePrefix ?? ""}${block}\n`;
  const text = normalizeNewlines(current);
  if (BLOCK_RE.test(text)) return text.replace(BLOCK_RE, (_all, lead) => `${lead}${block}`);
  if (o.where === "top") {
    // Keep a shebang / YAML front matter first.
    const fm = /^(#![^\n]*\n|---\n[\s\S]*?\n---\n)/.exec(text);
    if (fm) return `${fm[0]}${block}\n\n${text.slice(fm[0].length).replace(/^\n+/, "")}`;
    return `${block}\n\n${text}`;
  }
  return `${text.replace(/\s+$/, "")}\n\n${block}\n`;
}

function removeBlock(current: string): string {
  return normalizeNewlines(current).replace(BLOCK_RE, "$1").replace(/\n{3,}/g, "\n\n").replace(/^\n+/, "");
}

const JSON_FMT = { formattingOptions: { insertSpaces: true, tabSize: 2, eol: "\n" } };

function parseJsonc(text: string | null): { ok: boolean; value: any } {
  if (text == null || !text.trim()) return { ok: true, value: {} };
  const errors: ParseError[] = [];
  const value = parse(text, errors, { allowTrailingComma: true, disallowComments: false });
  return { ok: errors.length === 0 && value && typeof value === "object", value };
}

const get = (obj: any, path: (string | number)[]) => path.reduce((o, k) => (o == null ? undefined : o[k]), obj);

function guessLayer(path: string): Layer {
  if (path.startsWith(".github/workflows") || path.startsWith(".rulebook/ci") || path === ".gitlab-ci.yml") return "ci";
  if (path.startsWith(".github")) return "copilot";
  if (path.startsWith(".claude/skills") || path === "CLAUDE.md") return "claude";
  if (path.includes("pre-commit")) return "precommit";
  if (path.includes("claude-audit") || path === ".claude/settings.json") return "audit";
  return "other";
}

export async function computePlan(host: Host, ws: Workspace, cfg: RulebookConfig): Promise<Plan> {
  const placed = placeRules(cfg);
  const outputs = buildOutputs(cfg, ws.det, placed);
  const owned = Object.keys(ws.state.files);
  const ownedBlocks = Object.keys(ws.state.blocks);
  const paths = [...new Set([...outputs.map((o) => o.path), ...owned, ...ownedBlocks])].filter((p) => p !== ".git/config");
  const cur = await host.readFiles(paths);
  const statuses: OutputStatus[] = [];

  for (const o of outputs) {
    const current = o.kind === "git" ? null : cur[o.path] ?? null;
    statuses.push({ output: o, current, ...statusOf(o, current, ws) });
  }

  // Files / blocks AI Rulebook wrote earlier but no longer produces (feature turned off, stack removed…)
  const filePaths = new Set(outputs.filter((o) => o.kind === "file").map((o) => o.path));
  const blockPaths = new Set(outputs.filter((o) => o.kind === "block").map((o) => o.path));
  for (const p of owned) {
    if (filePaths.has(p) || cur[p] == null) continue;
    statuses.push({ output: { kind: "file", id: `obsolete:${p}`, layer: guessLayer(p), path: p, content: "" }, state: "obsolete", current: cur[p] });
  }
  for (const p of ownedBlocks) {
    if (blockPaths.has(p) || cur[p] == null || extractBlock(cur[p] as string) == null) continue;
    statuses.push({
      output: { kind: "block", id: `obsolete-block:${p}`, layer: guessLayer(p), path: p, content: "", style: "html", where: "top" },
      state: "obsolete",
      current: cur[p],
    });
  }

  const pending = statuses.filter((s) => s.state === "missing" || s.state === "outdated" || s.state === "obsolete").length;
  const modified = statuses.filter((s) => s.state === "modified").length;
  return { rules: placed, statuses, tokens: tokenReport(placed, cfg), pending, modified };
}

function statusOf(o: Output, current: string | null, ws: Workspace): Pick<OutputStatus, "state" | "detail"> {
  switch (o.kind) {
    case "manual":
      return { state: "manual" };
    case "git":
      return { state: ws.det.hooksPath === o.value ? "ok" : "missing" };
    case "file": {
      if (current == null) return { state: "missing" };
      if (normalizeNewlines(current) === o.content) return { state: "ok" };
      return { state: ws.state.files[o.path] === hash(normalizeNewlines(current)) ? "outdated" : "modified" };
    }
    case "block": {
      if (current == null) return { state: "missing" };
      const inner = extractBlock(current);
      if (inner == null) return { state: "missing" };
      if (inner === o.content.trim()) return { state: "ok" };
      return { state: ws.state.blocks[o.path] === hash(inner) ? "outdated" : "modified" };
    }
    case "json": {
      const parsed = parseJsonc(current);
      if (!parsed.ok) return { state: "error", detail: "The file is not valid JSON; fix it or remove it." };
      const patches = o.patches(parsed.value);
      if (patches.every((p) => deepEqual(get(parsed.value, p.path), p.value))) return { state: "ok" };
      return { state: current == null ? "missing" : "outdated" };
    }
  }
}

export interface ApplyResult {
  written: string[];
  deleted: string[];
  skipped: string[];
  errors: string[];
}

/** Writes everything that is missing/outdated/obsolete. Hand-edited files only when `includeModified`. */
export async function applyPlan(host: Host, ws: Workspace, plan: Plan, includeModified: boolean): Promise<ApplyResult> {
  const res: ApplyResult = { written: [], deleted: [], skipped: [], errors: [] };
  const writes: WriteRequest[] = [];
  const deletes: string[] = [];
  const state: StateFile = { version: 1, files: { ...ws.state.files }, blocks: { ...ws.state.blocks } };
  let gitHooksPath: string | null = null;

  for (const s of plan.statuses) {
    const o = s.output;
    const act = s.state === "missing" || s.state === "outdated" || s.state === "obsolete" || (s.state === "modified" && includeModified);
    if (s.state === "modified" && !includeModified) res.skipped.push(o.path);

    // Keep state in sync for files that are already correct.
    if (s.state === "ok" && o.kind === "file") state.files[o.path] = hash(o.content);
    if (s.state === "ok" && o.kind === "block") state.blocks[o.path] = hash(o.content.trim());
    if (!act) continue;

    try {
      if (s.state === "obsolete") {
        if (o.kind === "file") {
          deletes.push(o.path);
          delete state.files[o.path];
        } else if (o.kind === "block" && s.current != null) {
          const rest = removeBlock(s.current);
          if (!rest.trim() || /^#!.*\s*$/.test(rest.trim())) deletes.push(o.path);
          else writes.push({ path: o.path, content: rest });
          delete state.blocks[o.path];
        }
        continue;
      }
      switch (o.kind) {
        case "file":
          writes.push({ path: o.path, content: o.content, executable: o.executable });
          state.files[o.path] = hash(o.content);
          break;
        case "block":
          writes.push({ path: o.path, content: upsertBlock(s.current ?? null, o), executable: o.executable });
          state.blocks[o.path] = hash(o.content.trim());
          break;
        case "json": {
          let text = s.current ?? "{}\n";
          const parsed = parseJsonc(text);
          for (const p of o.patches(parsed.value)) text = applyEdits(text, modify(text, p.path, p.value, JSON_FMT));
          writes.push({ path: o.path, content: text.endsWith("\n") ? text : `${text}\n` });
          break;
        }
        case "git":
          gitHooksPath = o.value;
          break;
      }
    } catch (e) {
      res.errors.push(`${o.path}: ${(e as Error).message}`);
    }
  }

  if (writes.length) {
    await host.writeFiles(writes);
    res.written.push(...writes.map((w) => w.path));
  }
  if (deletes.length) {
    await host.deleteFiles(deletes);
    res.deleted.push(...deletes);
  }
  if (gitHooksPath) {
    const g = await host.git(["config", "core.hooksPath", gitHooksPath]);
    if (g.code === 0) {
      res.written.push(`git config core.hooksPath ${gitHooksPath}`);
      ws.det.hooksPath = gitHooksPath;
    }
    else res.errors.push(`git config: ${g.stderr.trim()}`);
  }
  if (JSON.stringify(state) !== JSON.stringify(ws.state)) {
    await host.writeFiles([{ path: STATE_PATH, content: `${JSON.stringify(sortState(state), null, 2)}\n` }]);
    ws.state = state;
  }
  return res;
}

function sortState(s: StateFile): StateFile {
  const sort = (o: Record<string, string>) => Object.fromEntries(Object.entries(o).sort(([a], [b]) => a.localeCompare(b)));
  return { version: 1, files: sort(s.files), blocks: sort(s.blocks) };
}

export async function readAudit(host: Host, limit = 100): Promise<AuditEntry[]> {
  const r = await host.readFiles([AUDIT_LOG]);
  const text = r[AUDIT_LOG];
  if (!text) return [];
  const out: AuditEntry[] = [];
  for (const line of text.trim().split("\n").reverse()) {
    if (out.length >= limit) break;
    try {
      const e = JSON.parse(line);
      if (e && e.file) out.push({ ts: e.ts ?? "", agent: e.agent ?? "", tool: e.tool ?? "", file: e.file });
    } catch {
      /* skip */
    }
  }
  return out;
}

/** One-shot headless sync used by the IDE on startup / when rules.json changes. */
export async function autoSync(host: Host): Promise<{ ran: boolean; result?: ApplyResult; plan?: Plan }> {
  const ws = await loadWorkspace(host);
  if (!ws.cfg) return { ran: false };
  const plan = await computePlan(host, ws, ws.cfg);
  if (!ws.cfg.autoSync || plan.pending === 0) return { ran: false, plan };
  const result = await applyPlan(host, ws, plan, false);
  return { ran: true, result, plan: await computePlan(host, ws, ws.cfg) };
}
