import { CATALOG } from "../core/catalog";
import * as E from "../core/engine";
import type { Host, HostInfo } from "../core/host";
import { importDocument, type ImportedRule } from "../core/text";
import type { AuditEntry, Layer, OutputStatus, PlacedRule, Plan, RulebookConfig, Stack } from "../core/types";
import { createBridge, type HostEvent } from "./bridge";
import { setLang, t } from "./i18n";
import { I, LOGO } from "./icons";

type Tab = "overview" | "rules" | "enforce" | "org";
type Modal =
  | { kind: "import"; text: string; items: (ImportedRule & { on: boolean })[] | null }
  | { kind: "modified"; files: string[] };

const S = {
  host: null as Host | null,
  info: null as HostInfo | null,
  ws: null as E.Workspace | null,
  plan: null as Plan | null,
  tab: "overview" as Tab,
  loading: true,
  busy: false,
  filter: "",
  audit: [] as AuditEntry[],
  modal: null as Modal | null,
  open: new Set<string>(),
  copies: new Map<string, string>(),
  error: "",
};

const app = document.getElementById("app")!;
const esc = (s: unknown) =>
  String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]!);
const cfg = () => S.ws?.cfg ?? null;
const STACKS: Stack[] = ["java", "react", "typescript", "javascript"];
const STACK_NAME: Record<string, string> = { java: "Java", react: "React", typescript: "TypeScript", javascript: "JavaScript", general: "General" };
const LAYERS: Layer[] = ["copilot", "claude", "ide", "audit", "precommit", "ci", "other"];
const LAYER_ICON: Record<Layer, string> = { copilot: I.sparkle, claude: I.asterisk, ide: I.gear, audit: I.eye, precommit: I.commit, ci: I.shield, other: I.bot };

// ───────────── boot ─────────────

createBridge(onHostEvent).then(async (host) => {
  S.host = host;
  try {
    S.info = await host.info();
  } catch {
    S.info = { ide: "browser", lang: "en", workspace: null, version: "" };
  }
  setLang(S.info.lang || navigator.language);
  applyTheme(S.info);
  await reload(true);
});

// Re-read the project when the panel gets focus again (files may have changed: git pull, branch switch…).
let lastFocusReload = 0;
window.addEventListener("focus", () => {
  if (Date.now() - lastFocusReload < 3000 || S.busy || S.modal) return;
  lastFocusReload = Date.now();
  void reload(false);
});

function applyTheme(info: HostInfo) {
  const root = document.documentElement;
  if (info.theme) root.dataset.theme = info.theme;
  else if (document.body.classList.contains("vscode-light") || document.body.classList.contains("vscode-high-contrast-light")) root.dataset.theme = "light";
  for (const [k, v] of Object.entries(info.colors ?? {})) root.style.setProperty(`--h-${k}`, v);
}

function onHostEvent(e: HostEvent) {
  if (e.event === "refresh") void reload(false);
  if (e.event === "theme" && e.data) {
    applyTheme(e.data);
    render();
  }
}

async function reload(first: boolean) {
  if (!S.host) return;
  if (!S.info?.workspace) {
    S.loading = false;
    render();
    return;
  }
  try {
    S.ws = await E.loadWorkspace(S.host);
    if (S.ws.cfg) {
      S.plan = await E.computePlan(S.host, S.ws, S.ws.cfg);
      // Auto sync when the panel opens (IntelliJ has no background sync of its own).
      if (first && S.ws.cfg.autoSync && S.plan.pending > 0) {
        const r = await E.applyPlan(S.host, S.ws, S.plan, false);
        S.plan = await E.computePlan(S.host, S.ws, S.ws.cfg);
        const n = r.written.length + r.deleted.length;
        if (n) toast(t("toast.synced", { n }));
      }
      S.audit = await E.readAudit(S.host, 60);
    } else {
      S.plan = null;
    }
    S.error = "";
  } catch (e) {
    S.error = (e as Error).message;
  }
  S.loading = false;
  render();
}

async function replan() {
  if (S.host && S.ws?.cfg) S.plan = await E.computePlan(S.host, S.ws, S.ws.cfg);
}

let applyTimer: ReturnType<typeof setTimeout> | undefined;
/** Mutates the config, saves rules.json, re-plans and (with auto sync) applies after a short pause. */
async function change(mutate: (c: RulebookConfig) => void) {
  const c = cfg();
  if (!c || !S.host || !S.ws) return;
  mutate(c);
  await E.saveConfig(S.host, c);
  await replan();
  render();
  if (c.autoSync) {
    clearTimeout(applyTimer);
    applyTimer = setTimeout(() => void apply(false, true), 700);
  }
}

async function apply(includeModified: boolean, quiet = false) {
  if (!S.host || !S.ws?.cfg || !S.plan || S.busy) return;
  S.busy = true;
  render();
  try {
    await replan();
    const r = await E.applyPlan(S.host, S.ws, S.plan!, includeModified);
    await replan();
    const n = r.written.length + r.deleted.length;
    if (r.errors.length) toast(t("toast.error", { e: r.errors.join("; ") }), true);
    else if (n || !quiet) toast(n ? t("toast.applied", { n }) : t("toast.nothing"));
  } catch (e) {
    toast(t("toast.error", { e: (e as Error).message }), true);
  }
  S.busy = false;
  render();
}

async function setup(goTo: Tab, importAfter = false) {
  if (!S.host || !S.ws) return;
  S.ws.cfg = E.defaultConfig(S.ws.det);
  await E.saveConfig(S.host, S.ws.cfg);
  await replan();
  if (goTo === "overview") await apply(false);
  S.tab = goTo;
  if (importAfter) S.modal = { kind: "import", text: "", items: null };
  render();
}

// ───────────── toast ─────────────

function toast(msg: string, error = false) {
  let wrap = document.querySelector(".toast-wrap");
  if (!wrap) {
    wrap = document.createElement("div");
    wrap.className = "toast-wrap";
    document.body.appendChild(wrap);
  }
  const el = document.createElement("div");
  el.className = `toast${error ? " error" : ""}`;
  el.textContent = msg;
  wrap.appendChild(el);
  setTimeout(() => el.remove(), error ? 7000 : 3200);
}

// ───────────── render ─────────────

function render() {
  const scrollY = window.scrollY;
  const active = document.activeElement as HTMLElement | null;
  const focusId = active?.id;
  const sel = active instanceof HTMLInputElement || active instanceof HTMLTextAreaElement ? [active.selectionStart, active.selectionEnd] : null;

  S.copies.clear();
  app.innerHTML = view();

  if (focusId) {
    const el = document.getElementById(focusId) as HTMLInputElement | null;
    if (el) {
      el.focus();
      if (sel && sel[0] != null) el.setSelectionRange(sel[0], sel[1] ?? sel[0]);
    }
  }
  window.scrollTo(0, scrollY);
}

function view(): string {
  if (S.loading) return `${header(false)}<div class="center"><div class="spin"></div><div>${t("loading")}</div></div>`;
  if (!S.info?.workspace) return `${header(false)}<div class="center">${I.folder}<div>${t("empty.noWs")}</div></div>`;
  if (S.error) return `${header(false)}<div class="card"><b>${t("state.error")}</b><pre class="snippet">${esc(S.error)}</pre><button class="btn" data-act="refresh">${t("refresh")}</button></div>`;
  if (!cfg()) return header(false) + welcome() + modalView();
  const body = S.tab === "overview" ? overview() : S.tab === "rules" ? rulesView() : S.tab === "enforce" ? enforceView() : orgView();
  return header(true) + body + footbar() + modalView();
}

function header(withTabs: boolean): string {
  const tabs: [Tab, string][] = [
    ["overview", t("tab.overview")],
    ["rules", t("tab.rules")],
    ["enforce", t("tab.enforce")],
    ["org", t("tab.org")],
  ];
  const pending = S.plan?.pending ?? 0;
  return `<div class="top">
    <div class="brand">${LOGO}
      <div class="grow"><h1>AI Rulebook</h1><div class="sub">${esc(S.info?.workspace ?? "")}${S.info?.workspace ? " · " : ""}${t("app.tagline")}</div></div>
      <button class="icon-btn" title="${t("refresh")}" data-act="refresh">${I.refresh}</button>
    </div>
    ${withTabs ? `<div class="tabs">${tabs
      .map(([id, label]) => `<button class="${S.tab === id ? "on" : ""}" data-act="tab" data-arg="${id}">${label}${id === "overview" && pending ? ` <span class="badge warn plain">${pending}</span>` : ""}</button>`)
      .join("")}</div>` : ""}
  </div>`;
}

// ── Welcome (no rules.json yet)
function welcome(): string {
  const det = S.ws!.det;
  const found = det.stacks.map((s) => STACK_NAME[s] + (s === "java" && det.spring ? " · Spring Boot" : ""));
  const mods = [...det.javaModules.map((m) => `${m.dir || "/"} (${m.build})`), ...det.jsModules.map((m) => `${m.dir || "/"} (${m.pm})`)];
  const items: [string, string][] = [
    [I.sparkle, t("welcome.l.copilot")],
    [I.asterisk, t("welcome.l.claude")],
    [I.wrench, t("welcome.l.tools")],
    [I.commit, t("welcome.l.precommit")],
    [I.shield, t("welcome.l.ci")],
    [I.eye, t("welcome.l.audit")],
  ];
  return `<div class="hero">
      <h2>${t("welcome.title")}</h2>
      <p>${t("welcome.sub")}</p>
      <div class="actions">
        <button class="btn primary big" data-act="setup" ${S.busy ? "disabled" : ""}>${I.bolt}${t("welcome.start")}</button>
        <button class="btn big" data-act="review">${t("welcome.review")}</button>
        <button class="btn ghost big" data-act="setupImport">${I.upload}${t("welcome.import")}</button>
      </div>
    </div>
    <div class="card"><h2>${I.search}${t("welcome.detected")}</h2>
      ${found.length ? `<div class="chips">${found.map((f) => `<span class="chip">${esc(f)}</span>`).join("")}${mods.map((m) => `<span class="chip mono">${esc(m)}</span>`).join("")}</div>` : `<div class="muted">${t("welcome.none")}</div>`}
    </div>
    <div class="card"><h2>${I.bolt}${t("welcome.what")}</h2>
      <ul class="checklist">${items.map(([ic, txt]) => `<li><span class="dot">${ic}</span><span>${txt}</span></li>`).join("")}</ul>
    </div>`;
}

// ── Overview
function layerState(statuses: OutputStatus[]): string {
  if (!statuses.length) return "off";
  if (statuses.some((s) => s.state === "error")) return "error";
  if (statuses.some((s) => s.state === "modified")) return "modified";
  if (statuses.some((s) => s.state === "missing" || s.state === "outdated" || s.state === "obsolete")) return "pending";
  if (statuses.some((s) => s.state === "manual")) return "manual";
  return "ok";
}
const stateClass: Record<string, string> = { ok: "ok", pending: "warn", missing: "warn", outdated: "warn", obsolete: "warn", modified: "info", manual: "info", error: "err", off: "" };

function overview(): string {
  const plan = S.plan!;
  const byLayer = new Map<Layer, OutputStatus[]>();
  for (const s of plan.statuses) {
    if (!byLayer.has(s.output.layer)) byLayer.set(s.output.layer, []);
    byLayer.get(s.output.layer)!.push(s);
  }
  const layers = LAYERS.filter((l) => l !== "other" || byLayer.has("other"));
  const active = layers.filter((l) => byLayer.get(l)?.some((s) => s.state !== "obsolete"));
  const okCount = active.filter((l) => layerState(byLayer.get(l)!) === "ok" || layerState(byLayer.get(l)!) === "manual").length;
  const synced = plan.pending === 0 && plan.modified === 0;
  const total = layers.length;
  const pct = total ? okCount / total : 0;
  const C = 2 * Math.PI * 27;

  const ring = `<svg class="ring" viewBox="0 0 64 64"><defs><linearGradient id="rg" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="var(--accent)"/><stop offset="1" stop-color="var(--accent-2)"/></linearGradient></defs>
    <circle class="bgc" cx="32" cy="32" r="27" fill="none" stroke-width="6"/>
    <circle class="fgc" cx="32" cy="32" r="27" fill="none" stroke-width="6" stroke-linecap="round" stroke-dasharray="${(C * pct).toFixed(1)} ${C.toFixed(1)}" transform="rotate(-90 32 32)"/>
    <text x="32" y="37" text-anchor="middle">${okCount}/${total}</text></svg>`;

  const statusHero = `<div class="hero"><div class="status-hero">${ring}
      <div class="grow">
        <h2>${synced ? t("ov.synced") : plan.pending ? t("ov.pending", { n: plan.pending }) : t("ov.modified", { n: plan.modified })}</h2>
        <p>${synced ? t("ov.syncedSub") : plan.pending ? t("ov.pendingSub") : t("mod.body")}</p>
        <div class="actions">
          ${plan.pending ? `<button class="btn primary" data-act="apply" ${S.busy ? "disabled" : ""}>${S.busy ? `<span class="spin" style="width:14px;height:14px"></span>` : I.bolt}${t("ov.apply")}</button>` : ""}
          ${plan.modified ? `<button class="btn" data-act="applyModified">${t("ov.applyAll")}</button>` : ""}
          <span class="badge plain">${t("ov.layersOk", { ok: okCount, all: total })}</span>
        </div>
      </div></div></div>`;

  return statusHero + tokensCard(plan) + `<div class="card"><h2>${I.layers}${t("layers.title")}</h2><div class="layers">${layers.map((l) => layerView(l, byLayer.get(l) ?? [])).join("")}</div></div>`;
}

function tokensCard(plan: Plan): string {
  const tk = plan.tokens;
  const scopedTotal = Object.values(tk.scoped).reduce((a, b) => a + (b ?? 0), 0);
  const scopedDetail = Object.entries(tk.scoped).map(([s, n]) => `${STACK_NAME[s]} ${n}`).join(" · ");
  const pct = tk.baseline ? Math.max(0, Math.round((1 - tk.always / tk.baseline) * 100)) : 0;
  return `<div class="card"><h2>${I.gauge}${t("tok.title")}</h2>
    <div class="tiles">
      <div class="tile hl"><div class="k">${t("tok.always")}</div><div class="v">≈${tk.always}<small>token</small></div><div class="s">${t("tok.alwaysSub")}</div></div>
      <div class="tile"><div class="k">${t("tok.scoped")}</div><div class="v">≈${scopedTotal}<small>token</small></div><div class="s">${esc(scopedDetail) || t("tok.scopedSub")}</div></div>
      <div class="tile"><div class="k">${t("tok.ondemand")}</div><div class="v">≈${tk.onDemand}<small>token</small></div><div class="s">${t("tok.ondemandSub")}</div></div>
      <div class="tile zero"><div class="k">${t("tok.tool")}</div><div class="v">0<small>token</small></div><div class="s">${t("tok.toolSub", { n: tk.toolRules })}</div></div>
    </div>
    ${tk.baseline ? `<div class="bar"><span style="width:${Math.max(3, 100 - pct)}%"></span></div><div class="saving">${t("tok.saving", { base: tk.baseline, now: tk.always, pct })}</div>` : ""}
  </div>`;
}

function layerView(layer: Layer, statuses: OutputStatus[]): string {
  const st = layerState(statuses);
  const open = S.open.has(layer);
  const label = st === "pending" ? t("state.pending") : t(`state.${st}`);
  const files = statuses
    .map((s) => {
      const o = s.output;
      const canOpen = o.kind !== "git" && o.kind !== "manual" && s.state !== "obsolete" && s.state !== "missing";
      let manual = "";
      if (o.kind === "manual") {
        const key = `m:${o.id}`;
        S.copies.set(key, o.text);
        manual = `<div class="manual"><div class="small muted">${esc(o.hint)}</div><pre class="snippet">${esc(o.text)}</pre><button class="btn sm" data-act="copy" data-arg="${key}" style="margin-top:6px">${I.copy}${t("copy")}</button></div>`;
      }
      return `<div class="file">
          <span class="badge ${stateClass[s.state] ?? ""}">${t(`state.${s.state}`)}</span>
          <span class="p grow" title="${esc(o.path)}">${esc(o.kind === "git" ? (o.label ?? o.path) : o.path)}</span>
          ${o.label && o.kind !== "git" ? `<span class="lbl">${esc(o.label)}</span>` : ""}
          ${canOpen ? `<button class="icon-btn" title="${t("open")}" data-act="openFile" data-arg="${esc(o.path)}">${I.external}</button>` : ""}
        </div>${s.detail ? `<div class="file"><span class="small muted">${esc(s.detail)}</span></div>` : ""}${manual}`;
    })
    .join("");
  return `<div class="layer ${open ? "open" : ""} ${st === "off" ? "off" : ""}">
    <div class="layer-head" data-act="toggleLayer" data-arg="${layer}">
      <span class="ico">${LAYER_ICON[layer]}</span>
      <div class="grow"><div class="t">${t(`layer.${layer}`)}</div><div class="d">${t(`layerd.${layer}`)}${statuses.length ? ` · ${t("items", { n: statuses.length })}` : ""}</div></div>
      <span class="badge ${stateClass[st]}">${label}</span>
      <span class="chev">${I.chevron}</span>
    </div>
    ${open && statuses.length ? `<div class="files">${files}</div>` : ""}
  </div>`;
}

// ── Rules
function rulesView(): string {
  const c = cfg()!;
  const det = S.ws!.det;
  const stackChips = STACKS.map((s) => `<button class="chip ${c.stacks.includes(s) ? "on" : ""}" data-act="stack" data-arg="${s}">${STACK_NAME[s]}</button>`).join("");
  const springChip = c.stacks.includes("java") || det.spring ? `<button class="chip ${c.spring ? "on" : ""}" data-act="spring">Spring Boot</button>` : "";
  return `<div class="card">
      <h2>${I.code}${t("rules.stacks")}</h2>
      <div class="chips">${stackChips}${springChip}</div>
      <div class="row wrap" style="margin-top:14px">
        <div class="grow"><div style="font-weight:500">${t("rules.budget")}</div><div class="small muted">${t("rules.budgetHint")}</div></div>
        <div class="stepper"><button data-act="budget" data-arg="-1">−</button><span>${c.budget}</span><button data-act="budget" data-arg="1">+</button></div>
      </div>
    </div>
    <div class="card">
      <div class="toolbar">
        <input id="new-rule" class="input grow" placeholder="${esc(t("rules.addPh"))}" />
        <button class="btn" data-act="addRule">${I.plus}${t("rules.add")}</button>
        <button class="btn" data-act="import">${I.upload}${t("rules.import")}</button>
      </div>
      <div class="small muted" style="margin-top:10px">${t("rules.autoNote")}</div>
      <input id="rule-filter" class="input" style="width:100%;margin-top:10px" placeholder="${esc(t("rules.search"))}" value="${esc(S.filter)}" />
    </div>
    <div id="rule-list">${ruleList()}</div>`;
}

function ruleList(): string {
  const plan = S.plan!;
  const q = S.filter.trim().toLowerCase();
  const rules = plan.rules.filter((p) => !q || p.rule.text.toLowerCase().includes(q) || (p.rule.enforcedBy ?? "").toLowerCase().includes(q));
  if (!rules.length) return `<div class="center" style="min-height:120px">${t("rules.empty")}</div>`;
  const sections: { key: string; title: string; items: PlacedRule[]; tok?: number }[] = [];
  sections.push({ key: "always", title: t("sec.always"), items: rules.filter((r) => r.placement === "always"), tok: plan.tokens.always });
  for (const s of STACKS) {
    const items = rules.filter((r) => r.placement === "scoped" && r.rule.stack === s);
    if (items.length) sections.push({ key: s, title: t("sec.scoped", { stack: STACK_NAME[s] }), items, tok: plan.tokens.scoped[s] });
  }
  sections.push({ key: "onDemand", title: t("sec.onDemand"), items: rules.filter((r) => r.placement === "onDemand"), tok: plan.tokens.onDemand });
  sections.push({ key: "tool", title: t("sec.tool"), items: rules.filter((r) => r.placement === "tool"), tok: 0 });
  sections.push({ key: "off", title: t("sec.off"), items: rules.filter((r) => r.placement === "off") });
  return sections
    .filter((s) => s.items.length)
    .map(
      (s) => `<div class="section-title">${s.title}<span class="count">${s.items.length}</span>${s.tok != null ? `<span class="tok">≈${s.tok} token</span>` : ""}</div>
      ${s.items.map(ruleRow).join("")}`
    )
    .join("");
}

function ruleRow(p: PlacedRule): string {
  const r = p.rule;
  const meta = [
    r.stack !== "general" ? `<span class="badge plain">${STACK_NAME[r.stack]}</span>` : "",
    r.priority === 3 ? `<span class="badge warn plain">P1</span>` : "",
    r.enforcedBy ? `<span class="badge plain" title="${esc(r.enforcedBy)}">${I.check} ${esc(r.enforcedBy)}</span>` : "",
    r.custom ? `<span class="badge info plain">${t("rule.custom")}</span>` : "",
  ].join("");
  return `<div class="rule ${p.enabled ? "" : "off"}">
    <button class="sw ${p.enabled ? "on" : ""}" data-act="rule" data-arg="${esc(r.id)}" aria-label="toggle"></button>
    <div class="txt"><div>${esc(r.text)}</div>${meta.trim() ? `<div class="meta">${meta}</div>` : ""}</div>
    ${r.custom ? `<button class="icon-btn" title="${t("rule.delete")}" data-act="delRule" data-arg="${esc(r.id)}">${I.trash}</button>` : ""}
  </div>`;
}

// ── Enforcement
function sw(on: boolean, act: string, arg = ""): string {
  return `<button class="sw ${on ? "on" : ""}" data-act="${act}" data-arg="${esc(arg)}" aria-label="toggle"></button>`;
}
function opt(on: boolean, act: string, arg: string, title: string, hint = ""): string {
  return `<div class="opt">${sw(on, act, arg)}<div class="grow"><div>${title}</div>${hint ? `<div class="small muted">${hint}</div>` : ""}</div></div>`;
}

function enforceView(): string {
  const c = cfg()!;
  const det = S.ws!.det;
  const seg = (cur: string, act: string, opts: [string, string][]) =>
    `<div class="seg">${opts.map(([v, l]) => `<button class="${cur === v ? "on" : ""}" data-act="${act}" data-arg="${v}">${l}</button>`).join("")}</div>`;
  const yes = (b: boolean) => (b ? `<span class="badge ok plain">✓</span>` : `<span class="badge plain">–</span>`);

  const tools = [
    ...det.jsModules.map((m) => `<div class="row"><span class="mono grow">${esc(m.dir || "/")}</span><span>ESLint ${yes(m.eslint)}</span><span>Prettier ${yes(m.prettier)}</span></div>`),
    ...det.javaModules.map((m) => `<div class="row"><span class="mono grow">${esc(m.dir || "/")} · ${m.build}</span><span>Spotless ${yes(m.spotless)}</span><span>Checkstyle ${yes(m.checkstyle)}</span></div>`),
  ].join("");

  const mods = E.ciModules(c, det);
  const audit = S.audit.length
    ? `<div class="audit">${S.audit
        .map((a) => `<div class="e"><span class="when">${esc(fmtTime(a.ts))}</span><span class="badge plain">${esc(a.tool || a.agent)}</span><span class="mono grow" style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${esc(a.file)}</span><button class="icon-btn" data-act="openFile" data-arg="${esc(a.file)}">${I.external}</button></div>`)
        .join("")}</div>`
    : `<div class="small muted">${t("en.noAudit")}</div>`;

  return `<div class="card"><h2>${I.bot}${t("en.outputs")}</h2>
      ${opt(c.outputs.copilot, "out", "copilot", t("en.copilot"), ".github/copilot-instructions.md · .github/instructions/")}
      ${opt(c.outputs.claude, "out", "claude", t("en.claude"), "CLAUDE.md · .claude/skills/")}
      ${opt(c.outputs.ideSettings, "out", "ideSettings", t("en.ide"), ".vscode/settings.json")}
      ${opt(c.outputs.agentsMd, "out", "agentsMd", t("en.agents"), "AGENTS.md")}
      ${opt(c.autoSync, "autoSync", "", t("en.auto"), t("en.autoHint"))}
    </div>
    <div class="card"><h2>${I.commit}${t("en.precommit")}</h2>
      ${det.isGit ? `<div class="row wrap"><div class="grow small muted">${t("en.pcHint")}</div>${seg(c.precommit, "pc", [["off", t("pc.off")], ["warn", t("pc.warn")], ["block", t("pc.block")]])}</div>
      <div class="small" style="margin-top:12px;font-weight:600">${t("en.tools")}</div>
      <div class="tools-list">${tools || `<div class="small muted">${t("en.noModules")}</div>`}</div>` : `<div class="small muted">${t("en.notGit")}</div>`}
    </div>
    <div class="card"><h2>${I.shield}${t("en.ci")}</h2>
      <div class="row wrap"><div class="grow small muted">${t("en.ciHint")}</div>${seg(c.ci.provider, "ci", [["off", t("ci.off")], ["github", "GitHub"], ["gitlab", "GitLab"], ["jenkins", "Jenkins"]])}</div>
      ${c.ci.provider !== "off" ? `<div class="kv">
        <label for="pk">${t("en.projectKey")}</label><input id="pk" class="input" data-bind="projectKey" value="${esc(c.ci.projectKey)}" placeholder="my-project" />
        ${mods.length > 1 ? mods.map((m, i) => `<label for="mk${i}">${t("en.moduleKey", { m: esc(m.dir || m.name) })}</label><input id="mk${i}" class="input" data-bind="moduleKey" data-arg="${esc(m.dir)}" value="${esc(m.key)}" />`).join("") : ""}
      </div>` : ""}
    </div>
    <div class="card"><h2>${I.eye}${t("en.audit")}</h2>
      ${opt(c.audit.claudeHook && c.outputs.claude, "hook", "", t("en.claudeHook"), ".rulebook/audit/ai-edits.jsonl")}
      <div class="small" style="margin-top:8px;font-weight:600">${t("en.recent")}</div>
      ${audit}
    </div>`;
}

function fmtTime(ts: string): string {
  const d = new Date(ts);
  if (Number.isNaN(d.getTime())) return ts;
  return d.toLocaleString(undefined, { month: "short", day: "2-digit", hour: "2-digit", minute: "2-digit" });
}

// ── Organization
function orgView(): string {
  const c = cfg()!;
  const copilot = E.orgCopilotText(c);
  const claude = E.orgClaudeMd(c);
  S.copies.set("org:copilot", copilot);
  S.copies.set("org:claude", claude);
  const paths: [string, string][] = [
    ["macOS", "/Library/Application Support/ClaudeCode/CLAUDE.md"],
    ["Linux", "/etc/claude-code/CLAUDE.md"],
    ["Windows", "C:\\Program Files\\ClaudeCode\\CLAUDE.md"],
  ];
  paths.forEach(([os, p]) => S.copies.set(`path:${os}`, p));
  return `<div class="card"><h2>${I.sparkle}${t("org.copilot")} <span class="hint">${t("org.chars", { n: copilot.length })}</span></h2>
      <div class="small muted">${t("org.copilotHint")}</div>
      <pre class="snippet">${esc(copilot)}</pre>
      <div class="row" style="margin-top:8px"><button class="btn sm" data-act="copy" data-arg="org:copilot">${I.copy}${t("copy")}</button></div>
    </div>
    <div class="card"><h2>${I.asterisk}${t("org.claude")}</h2>
      <div class="small muted">${t("org.claudeHint")}</div>
      <div class="paths">${paths.map(([os, p]) => `<div class="row"><span class="os">${os}</span><code class="grow">${esc(p)}</code><button class="icon-btn" data-act="copy" data-arg="path:${os}">${I.copy}</button></div>`).join("")}</div>
      <pre class="snippet">${esc(claude)}</pre>
      <div class="row" style="margin-top:8px"><button class="btn sm" data-act="copy" data-arg="org:claude">${I.copy}${t("copy")}</button><button class="btn sm" data-act="saveClaude">${I.download}${t("org.save")}</button></div>
    </div>
    <div class="card"><h2>${I.book}${t("org.profile")}</h2>
      <div class="small muted">${t("org.profileHint")}</div>
      <div class="row" style="margin-top:10px"><button class="btn" data-act="exportProfile">${I.download}${t("org.export")}</button><button class="btn" data-act="importProfile">${I.upload}${t("org.importProfile")}</button><button class="btn ghost" data-act="openFile" data-arg=".rulebook/rules.json">${I.external}rules.json</button></div>
    </div>`;
}

// ── Footer & modals
function footbar(): string {
  const c = cfg();
  if (!c || c.autoSync || !S.plan?.pending || S.tab === "overview") return "";
  return `<div class="footbar"><span>${t("foot.pending", { n: S.plan.pending })}</span><button class="btn primary sm" data-act="apply">${t("ov.apply")}</button></div>`;
}

function modalView(): string {
  const m = S.modal;
  if (!m) return "";
  if (m.kind === "modified") {
    return `<div class="modal-wrap" data-act="closeModal"><div class="modal" data-stop="1">
      <h3>${t("mod.title")}</h3><div class="muted">${t("mod.body")}</div>
      <pre class="snippet">${m.files.map(esc).join("\n")}</pre>
      <div class="actions"><button class="btn" data-act="closeModal">${t("imp.cancel")}</button><button class="btn primary" data-act="confirmModified">${t("mod.overwrite")}</button></div>
    </div></div>`;
  }
  const items = m.items;
  const list = items
    ? items.length
      ? `<div class="imp-list">${items
          .map((it, i) => `<div class="rule ${it.on ? "" : "off"}">${sw(it.on, "impToggle", String(i))}<div class="txt"><div>${esc(it.rule.text)}</div><div class="meta">
            <span class="badge plain">${STACK_NAME[it.rule.stack]}</span>
            ${it.rule.kind === "mechanical" ? `<span class="badge ok plain">${t("tok.tool")} · 0 token</span>` : ""}
            ${it.rule.priority === 3 ? `<span class="badge warn plain">P1</span>` : ""}
            ${it.duplicateOf ? `<span class="badge info plain">${t("imp.dup")}</span>` : ""}
          </div></div></div>`)
          .join("")}</div>`
      : `<div class="muted" style="margin-top:10px">${t("imp.none")}</div>`
    : "";
  const n = items?.filter((i) => i.on).length ?? 0;
  return `<div class="modal-wrap" data-act="closeModal"><div class="modal" data-stop="1">
    <h3>${t("imp.title")}</h3><div class="muted small">${t("imp.hint")}</div>
    ${items ? list : `<textarea id="imp-text" class="input" style="margin-top:12px" placeholder="${esc(t("imp.ph"))}">${esc(m.text)}</textarea>`}
    <div class="actions">
      ${items ? `<button class="btn ghost" data-act="impBack">←</button>` : `<button class="btn ghost" data-act="impPick">${I.upload}${t("imp.pick")}</button>`}
      <span class="grow"></span>
      <button class="btn" data-act="closeModal">${t("imp.cancel")}</button>
      ${items ? `<button class="btn primary" data-act="impAdd" ${n ? "" : "disabled"}>${t("imp.add", { n })}</button>` : `<button class="btn primary" data-act="impAnalyze">${t("imp.analyze")}</button>`}
    </div>
  </div></div>`;
}

// ───────────── events ─────────────

app.addEventListener("click", async (ev) => {
  const target = ev.target as HTMLElement;
  const el = target.closest<HTMLElement>("[data-act]");
  if (!el) return;
  // Clicks inside a modal must not close it.
  if (el.dataset.act === "closeModal" && el.classList.contains("modal-wrap") && target.closest("[data-stop]")) return;
  const act = el.dataset.act!;
  const arg = el.dataset.arg ?? "";
  const host = S.host!;
  try {
    await handle(act, arg, host);
  } catch (e) {
    toast(t("toast.error", { e: (e as Error).message }), true);
  }
});

async function handle(act: string, arg: string, host: Host) {
  switch (act) {
    case "tab":
      S.tab = arg as Tab;
      render();
      window.scrollTo(0, 0);
      return;
    case "refresh":
      S.loading = true;
      render();
      await reload(false);
      return;
    case "setup":
      await setup("overview");
      return;
    case "review":
      await setup("rules");
      return;
    case "setupImport":
      await setup("rules", true);
      return;
    case "apply":
      await apply(false);
      return;
    case "applyModified":
      S.modal = { kind: "modified", files: S.plan!.statuses.filter((s) => s.state === "modified").map((s) => s.output.path) };
      render();
      return;
    case "confirmModified":
      S.modal = null;
      await apply(true);
      return;
    case "closeModal":
      S.modal = null;
      render();
      return;
    case "toggleLayer":
      S.open.has(arg) ? S.open.delete(arg) : S.open.add(arg);
      render();
      return;
    case "openFile":
      await host.openFile(arg);
      return;
    case "copy": {
      const text = S.copies.get(arg);
      if (text != null) {
        await host.copy(text);
        toast(t("copied"));
      }
      return;
    }
    case "stack":
      await change((c) => {
        const s = arg as Stack;
        c.stacks = c.stacks.includes(s) ? c.stacks.filter((x) => x !== s) : STACKS.filter((x) => x === s || c.stacks.includes(x));
      });
      return;
    case "spring":
      await change((c) => (c.spring = !c.spring));
      return;
    case "budget":
      await change((c) => (c.budget = Math.max(0, Math.min(40, c.budget + Number(arg)))));
      return;
    case "rule":
      await change((c) => {
        const p = S.plan!.rules.find((r) => r.rule.id === arg);
        if (!p) return;
        const def = p.rule.defaultOn !== false;
        const next = !p.enabled;
        if (p.rule.custom) {
          const cr = c.custom.find((x) => x.id === arg);
          if (cr) cr.defaultOn = next;
        } else if (next === def) delete c.enabled[arg];
        else c.enabled[arg] = next;
      });
      return;
    case "delRule":
      await change((c) => (c.custom = c.custom.filter((r) => r.id !== arg)));
      return;
    case "addRule": {
      const input = document.getElementById("new-rule") as HTMLInputElement | null;
      const text = input?.value.trim();
      if (!text) return;
      const imported = importDocument(text, []);
      const items = imported.length ? imported : [];
      if (!items.length) return;
      await change((c) => c.custom.push(...items.map((i) => i.rule).filter((r) => !c.custom.some((x) => x.id === r.id))));
      toast(t("toast.added", { n: items.length }));
      return;
    }
    case "import":
      S.modal = { kind: "import", text: "", items: null };
      render();
      return;
    case "impPick": {
      const f = await host.pickFile(t("imp.title"));
      if (f && S.modal?.kind === "import") {
        S.modal.text = f.content;
        render();
      }
      return;
    }
    case "impAnalyze": {
      if (S.modal?.kind !== "import") return;
      const ta = document.getElementById("imp-text") as HTMLTextAreaElement | null;
      S.modal.text = ta?.value ?? S.modal.text;
      const c = cfg()!;
      S.modal.items = importDocument(S.modal.text, [...CATALOG, ...c.custom]).map((i) => ({ ...i, on: !i.duplicateOf }));
      render();
      return;
    }
    case "impBack":
      if (S.modal?.kind === "import") S.modal.items = null;
      render();
      return;
    case "impToggle":
      if (S.modal?.kind === "import" && S.modal.items) {
        const it = S.modal.items[Number(arg)];
        it.on = !it.on;
        render();
      }
      return;
    case "impAdd": {
      if (S.modal?.kind !== "import" || !S.modal.items) return;
      const add = S.modal.items.filter((i) => i.on).map((i) => i.rule);
      S.modal = null;
      await change((c) => c.custom.push(...add.filter((r) => !c.custom.some((x) => x.id === r.id))));
      toast(t("toast.added", { n: add.length }));
      return;
    }
    case "out":
      await change((c) => {
        const k = arg as keyof RulebookConfig["outputs"];
        c.outputs[k] = !c.outputs[k];
      });
      return;
    case "autoSync":
      await change((c) => (c.autoSync = !c.autoSync));
      return;
    case "hook":
      await change((c) => {
        c.audit.claudeHook = !(c.audit.claudeHook && c.outputs.claude);
        if (c.audit.claudeHook) c.outputs.claude = true;
      });
      return;
    case "pc":
      await change((c) => (c.precommit = arg as RulebookConfig["precommit"]));
      return;
    case "ci":
      await change((c) => (c.ci.provider = arg as RulebookConfig["ci"]["provider"]));
      return;
    case "saveClaude": {
      const p = await host.saveFile("CLAUDE.md", E.orgClaudeMd(cfg()!));
      if (p) toast(t("toast.saved", { p }));
      return;
    }
    case "exportProfile": {
      const c = cfg()!;
      const p = await host.saveFile("rulebook-profile.json", `${JSON.stringify({ ...c, ci: { ...c.ci, moduleKeys: {} } }, null, 2)}\n`);
      if (p) toast(t("toast.saved", { p }));
      return;
    }
    case "importProfile": {
      const f = await host.pickFile(t("org.importProfile"));
      if (!f || !S.ws) return;
      const parsed = JSON.parse(f.content);
      const next = E.normalizeConfig(parsed, S.ws.det);
      // Keep project-specific parts from the current config.
      const cur = cfg()!;
      next.stacks = cur.stacks;
      next.spring = cur.spring;
      next.ci = { ...next.ci, projectKey: cur.ci.projectKey, moduleKeys: cur.ci.moduleKeys };
      await change((c) => Object.assign(c, next));
      return;
    }
  }
}

app.addEventListener("input", (ev) => {
  const el = ev.target as HTMLInputElement;
  if (el.id === "rule-filter") {
    S.filter = el.value;
    const list = document.getElementById("rule-list");
    if (list) list.innerHTML = ruleList();
  }
  if (el.id === "imp-text" && S.modal?.kind === "import") S.modal.text = el.value;
});

app.addEventListener("change", async (ev) => {
  const el = ev.target as HTMLInputElement;
  const bind = el.dataset.bind;
  if (!bind) return;
  const v = el.value.trim();
  if (bind === "projectKey") await change((c) => (c.ci.projectKey = v));
  if (bind === "moduleKey") await change((c) => {
    const dir = el.dataset.arg ?? "";
    if (v) c.ci.moduleKeys[dir] = v;
    else delete c.ci.moduleKeys[dir];
  });
});

app.addEventListener("keydown", (ev) => {
  const el = ev.target as HTMLElement;
  if (ev.key === "Enter" && el.id === "new-rule") void handle("addRule", "", S.host!);
  if (ev.key === "Escape" && S.modal) {
    S.modal = null;
    render();
  }
});
