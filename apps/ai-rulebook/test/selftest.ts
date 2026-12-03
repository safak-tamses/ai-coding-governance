// End-to-end check of the core against a throw-away sample repository.
import { execFileSync } from "node:child_process";
import { mkdtempSync, mkdirSync, readFileSync, writeFileSync, existsSync, statSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import * as path from "node:path";
import { applyPlan, computePlan, defaultConfig, loadWorkspace, readAudit, saveConfig, orgCopilotText } from "../src/core/engine";
import { importDocument } from "../src/core/text";
import { CATALOG } from "../src/core/catalog";
import { FsHost } from "../src/node/fsHost";

let failed = 0;
const ok = (cond: unknown, msg: string) => {
  console.log(`${cond ? "✓" : "✗"} ${msg}`);
  if (!cond) failed++;
};

const root = mkdtempSync(path.join(process.env.TEST_TMP || tmpdir(), "rulebook-"));
const w = (p: string, c: string) => {
  mkdirSync(path.dirname(path.join(root, p)), { recursive: true });
  writeFileSync(path.join(root, p), c);
};
w("backend/pom.xml", `<project><properties><java.version>21</java.version></properties><dependencies><dependency><groupId>org.springframework.boot</groupId><artifactId>spring-boot-starter-web</artifactId></dependency></dependencies><build><plugins><plugin><artifactId>spotless-maven-plugin</artifactId></plugin></plugins></build></project>`);
w("backend/mvnw", "#!/bin/sh\n");
w("backend/src/main/java/com/acme/App.java", "class App {}");
w("frontend/package.json", JSON.stringify({ dependencies: { react: "18" }, devDependencies: { typescript: "5", eslint: "9", prettier: "3" } }));
w("frontend/tsconfig.json", "{}");
w("frontend/src/App.tsx", "export const App = () => null;");
w(".github/workflows/build.yml", "name: build\n");
w("CLAUDE.md", "# Team notes\n\nRun `make dev` to start.\n");
w(".vscode/settings.json", `{\n  // keep my comment\n  "editor.formatOnSave": true,\n}\n`);
execFileSync("git", ["init", "-q"], { cwd: root });

(async () => {
  const host = new FsHost(root);
  let ws = await loadWorkspace(host);
  ok(ws.cfg === null, "no config before setup");
  ok(ws.det.stacks.join(",") === "java,react,typescript", `stacks detected: ${ws.det.stacks.join(",")}`);
  ok(ws.det.spring, "spring detected");
  ok(ws.det.javaModules[0]?.dir === "backend" && ws.det.javaModules[0].spotless && ws.det.javaModules[0].wrapper && ws.det.javaModules[0].javaVersion === "21", "java module: backend, spotless, wrapper, java 21");
  ok(ws.det.jsModules[0]?.dir === "frontend" && ws.det.jsModules[0].eslint && ws.det.jsModules[0].prettier, "js module: frontend, eslint, prettier");
  ok(ws.det.ciGuess === "github", "CI guessed: github");

  const cfg = defaultConfig(ws.det);
  cfg.ci.projectKey = "acme-shop";
  await saveConfig(host, cfg);
  ws = await loadWorkspace(host);
  let plan = await computePlan(host, ws, ws.cfg!);
  ok(plan.pending > 8, `pending outputs before apply: ${plan.pending}`);
  const t = plan.tokens;
  console.log("  tokens:", JSON.stringify(t));
  ok(t.always > 0 && t.always < 300, `always-loaded tokens small: ${t.always}`);
  ok(t.baseline > t.always * 2, `baseline ${t.baseline} > 2× always ${t.always}`);

  const res = await applyPlan(host, ws, plan, false);
  ok(res.errors.length === 0, `apply without errors ${res.errors.join("; ")}`);
  console.log("  written:", res.written.join(", "));

  plan = await computePlan(host, ws, ws.cfg!);
  ok(plan.pending === 0 && plan.modified === 0, `in sync after apply (pending ${plan.pending}, modified ${plan.modified}) ${plan.statuses.filter((s) => s.state !== "ok" && s.state !== "manual").map((s) => s.output.path + ":" + s.state).join(",")}`);

  const claude = readFileSync(path.join(root, "CLAUDE.md"), "utf8");
  ok(claude.includes("Run `make dev` to start.") && claude.includes(">>> ai-rulebook"), "CLAUDE.md keeps user content + managed block");
  ok(claude.includes("rulebook-java") && claude.includes("rulebook-react"), "CLAUDE.md points to skills");
  const vs = readFileSync(path.join(root, ".vscode/settings.json"), "utf8");
  ok(vs.includes("// keep my comment") && vs.includes('"github.copilot.chat.agent.autoFix": false'), "VS Code settings merged, comment kept");
  const skill = readFileSync(path.join(root, ".claude/skills/rulebook-java/SKILL.md"), "utf8");
  ok(skill.startsWith("---\nname: rulebook-java\n") && skill.includes("constructor injection"), "Java skill generated");
  const ins = readFileSync(path.join(root, ".github/instructions/rulebook-react.instructions.md"), "utf8");
  ok(ins.startsWith('---\napplyTo: "**/*.{jsx,tsx}"'), "React instructions scoped to jsx/tsx");
  const cs = JSON.parse(readFileSync(path.join(root, ".claude/settings.json"), "utf8"));
  ok(cs.hooks.PostToolUse[0].hooks[0].command.includes("claude-audit.sh"), "Claude hook registered");
  ok(execFileSync("git", ["config", "core.hooksPath"], { cwd: root }).toString().trim() === ".githooks", "git hooksPath set");
  ok((statSync(path.join(root, ".githooks/pre-commit")).mode & 0o111) !== 0, "pre-commit hook executable");
  ok(existsSync(path.join(root, ".github/workflows/ai-rulebook-quality-gate.yml")), "GitHub quality gate workflow");
  const wf = readFileSync(path.join(root, ".github/workflows/ai-rulebook-quality-gate.yml"), "utf8");
  ok(wf.includes("acme-shop-backend") && wf.includes("acme-shop-frontend") && wf.includes("./mvnw -B verify"), "workflow per module with keys");

  // Shell scripts must be valid sh
  for (const s of [".rulebook/hooks/pre-commit.sh", ".rulebook/hooks/claude-audit.sh", ".githooks/pre-commit"]) {
    try {
      execFileSync("sh", ["-n", path.join(root, s)]);
      ok(true, `sh -n ${s}`);
    } catch (e) {
      ok(false, `sh -n ${s}: ${(e as Error).message}`);
    }
  }

  // Audit hook behaves: silent, exit 0, writes a log line
  const out = execFileSync("sh", [path.join(root, ".rulebook/hooks/claude-audit.sh")], {
    input: JSON.stringify({ tool_name: "Edit", tool_input: { file_path: path.join(root, "backend/src/main/java/com/acme/App.java"), old_string: "a", new_string: "b" } }),
    env: { ...process.env, CLAUDE_PROJECT_DIR: root },
  }).toString();
  ok(out === "", "audit hook prints nothing (no tokens back to the model)");
  const audit = await readAudit(host);
  ok(audit[0]?.file === "backend/src/main/java/com/acme/App.java" && audit[0].tool === "Edit", `audit entry: ${JSON.stringify(audit[0])}`);

  // Pre-commit runs: stage a TS file; eslint is not installed → it must skip gracefully, not fail.
  execFileSync("git", ["add", "frontend/src/App.tsx"], { cwd: root });
  const pc = execFileSync("sh", [path.join(root, ".rulebook/hooks/pre-commit.sh")], { cwd: root }).toString();
  ok(pc.includes("ESLint is not installed in frontend"), "pre-commit runs and skips missing eslint");

  // Hand edit → "modified", not overwritten by auto-sync
  const instPath = path.join(root, ".github/instructions/rulebook-java.instructions.md");
  writeFileSync(instPath, readFileSync(instPath, "utf8") + "- my own line\n");
  plan = await computePlan(host, ws, ws.cfg!);
  ok(plan.statuses.find((s) => s.output.path.endsWith("rulebook-java.instructions.md"))?.state === "modified", "hand-edited file detected as modified");
  const r2 = await applyPlan(host, ws, plan, false);
  ok(r2.skipped.includes(".github/instructions/rulebook-java.instructions.md"), "modified file skipped without consent");
  await applyPlan(host, ws, await computePlan(host, ws, ws.cfg!), true);

  // Remove React → its files become obsolete and are removed
  ws.cfg!.stacks = ws.cfg!.stacks.filter((s) => s !== "react");
  await saveConfig(host, ws.cfg!);
  plan = await computePlan(host, ws, ws.cfg!);
  ok(plan.statuses.some((s) => s.state === "obsolete" && s.output.path.includes("rulebook-react")), "react outputs obsolete after removing stack");
  await applyPlan(host, ws, plan, false);
  ok(!existsSync(path.join(root, ".claude/skills/rulebook-react")), "react skill folder removed");
  plan = await computePlan(host, ws, ws.cfg!);
  ok(plan.pending === 0, `in sync again (${plan.pending})`);

  // Turn Claude off → managed block removed from CLAUDE.md, user content stays
  ws.cfg!.outputs.claude = false;
  plan = await computePlan(host, ws, ws.cfg!);
  await applyPlan(host, ws, plan, false);
  const claude2 = readFileSync(path.join(root, "CLAUDE.md"), "utf8");
  ok(!claude2.includes("ai-rulebook") && claude2.includes("make dev"), "CLAUDE.md block removed, user notes kept");
  const cs2 = JSON.parse(readFileSync(path.join(root, ".claude/settings.json"), "utf8"));
  ok(!JSON.stringify(cs2).includes("claude-audit"), `hook removed from .claude/settings.json ${JSON.stringify(cs2)}`);

  // Importing a guideline document
  const doc = `# Backend
- You should always use constructor injection, never field injection with @Autowired.
- Indentation is 4 spaces.
- All money amounts must use BigDecimal, never double.
## Frontend
1. Components must be typed with interfaces.
2. Lütfen API çağrılarını sadece services klasöründeki fonksiyonlarla yapın.
Some intro text that is long enough to be considered but not a rule really maybe.
`;
  const imp = importDocument(doc, CATALOG);
  for (const i of imp) console.log(`  import: [${i.rule.stack}/${i.rule.kind}/p${i.rule.priority}] ${i.rule.text}${i.duplicateOf ? `  (dup of ${i.duplicateOf})` : ""}`);
  ok(imp.find((i) => i.rule.text.includes("BigDecimal"))?.rule.stack === "general" || imp.find((i) => i.rule.text.includes("BigDecimal"))?.rule.stack === "java", "money rule imported");
  ok(imp.find((i) => /Indentation/.test(i.rule.text))?.rule.kind === "mechanical", "formatting rule → tool-enforced");
  ok(!!imp.find((i) => /constructor injection/.test(i.rule.text))?.duplicateOf, "duplicate of catalog rule flagged");
  ok(imp.find((i) => /Components/.test(i.rule.text))?.rule.stack === "react", "component rule → react");
  ok(orgCopilotText(ws.cfg!).split("\n").length >= 5, "org Copilot text generated");

  if (!process.env.KEEP) rmSync(root, { recursive: true, force: true });
  else console.log("kept:", root);
  console.log(failed ? `\n${failed} FAILED` : "\nALL PASSED");
  process.exit(failed ? 1 : 0);
})().catch((e) => {
  console.error(e);
  process.exit(1);
});
