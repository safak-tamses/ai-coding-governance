import type { Host } from "./host";
import type { CiProvider, Detection, JavaModule, JsModule, Stack } from "./types";

const dirOf = (p: string) => (p.includes("/") ? p.slice(0, p.lastIndexOf("/")) : "");
const depth = (d: string) => (d ? d.split("/").length : 0);

/** Keeps only the top-most module directories (a Maven parent covers its child modules). */
function topMost(dirs: string[]): string[] {
  const sorted = [...new Set(dirs)].sort((a, b) => depth(a) - depth(b));
  const keep: string[] = [];
  for (const d of sorted) {
    if (!keep.some((k) => k === "" || d === k || d.startsWith(`${k}/`))) keep.push(d);
  }
  return keep;
}

export async function detect(host: Host): Promise<Detection> {
  const files = await host.listFiles(5, 20000);
  const set = new Set(files);

  const buildFiles = files.filter((f) => /(^|\/)(pom\.xml|build\.gradle(\.kts)?)$/.test(f));
  const pkgFiles = files.filter((f) => /(^|\/)package\.json$/.test(f));
  const javaDirs = topMost(buildFiles.map(dirOf));

  const toRead = [...buildFiles, ...pkgFiles, ".gitlab-ci.yml", ".git/hooks/pre-commit"];
  const content = await host.readFiles(toRead);

  // ── Java modules
  const javaModules: JavaModule[] = javaDirs.map((dir) => {
    const prefix = dir ? `${dir}/` : "";
    const pom = content[`${prefix}pom.xml`];
    const gradle = content[`${prefix}build.gradle`] ?? content[`${prefix}build.gradle.kts`];
    // Aggregate every build file inside the module (child modules may declare the plugins).
    const all = buildFiles
      .filter((f) => !dir || f.startsWith(prefix))
      .map((f) => content[f] ?? "")
      .join("\n");
    const ver =
      /<(?:java\.version|maven\.compiler\.release|maven\.compiler\.source)>\s*(\d+)/.exec(all)?.[1] ??
      /(?:languageVersion\s*=\s*JavaLanguageVersion\.of\(|sourceCompatibility\s*=\s*['"]?(?:JavaVersion\.VERSION_)?)(\d+)/.exec(all)?.[1] ??
      "17";
    return {
      dir,
      build: pom != null ? "maven" : "gradle",
      wrapper: pom != null ? set.has(`${prefix}mvnw`) : set.has(`${prefix}gradlew`),
      spotless: /spotless/i.test(all),
      checkstyle: /checkstyle/i.test(all),
      javaVersion: Number(ver) < 11 ? "17" : ver,
      spring: /spring-boot|org\.springframework/i.test(all),
    } satisfies JavaModule;
  });
  const hasJavaSources = files.some((f) => f.endsWith(".java"));

  // ── JS/TS modules (a package.json whose dir is not inside another JS module's node_modules)
  const jsModules: JsModule[] = [];
  for (const p of pkgFiles) {
    const dir = dirOf(p);
    let pkg: any = {};
    try {
      pkg = JSON.parse(content[p] ?? "{}");
    } catch {
      continue;
    }
    const deps = { ...(pkg.dependencies ?? {}), ...(pkg.devDependencies ?? {}) };
    const prefix = dir ? `${dir}/` : "";
    const has = (re: RegExp) => files.some((f) => f.startsWith(prefix) && re.test(f.slice(prefix.length)));
    const typescript = "typescript" in deps || set.has(`${prefix}tsconfig.json`);
    const react = "react" in deps || "next" in deps;
    const isApp = react || typescript || "eslint" in deps || has(/^src\/.*\.(js|jsx|ts|tsx|mjs)$/);
    if (!isApp) continue;
    jsModules.push({
      dir,
      eslint: "eslint" in deps || has(/^(\.eslintrc(\.\w+)?|eslint\.config\.\w+)$/),
      prettier: "prettier" in deps || has(/^(\.prettierrc(\.\w+)?|prettier\.config\.\w+)$/),
      typescript,
      react,
      pm: set.has(`${prefix}pnpm-lock.yaml`) ? "pnpm" : set.has(`${prefix}yarn.lock`) ? "yarn" : "npm",
    });
  }
  // Drop JS modules nested in another JS module (workspaces): the root one runs the tools.
  const jsTop = topMost(jsModules.map((m) => m.dir));
  const jsFinal = jsModules.filter((m) => jsTop.includes(m.dir));

  const stacks: Stack[] = [];
  if (javaModules.length || hasJavaSources) stacks.push("java");
  const anyTs = jsModules.some((m) => m.typescript) || files.some((f) => /\.tsx?$/.test(f) && !f.endsWith(".d.ts"));
  if (jsModules.some((m) => m.react)) stacks.push("react");
  if (anyTs) stacks.push("typescript");
  if (files.some((f) => /\.(js|jsx|mjs)$/.test(f) && !/(^|\/)(\w+\.config|\.eslintrc)\.(m?js|cjs)$/.test(f)) && (!anyTs || jsModules.some((m) => !m.typescript))) {
    stacks.push("javascript");
  }

  // ── Git & CI
  const rev = await host.git(["rev-parse", "--is-inside-work-tree"]).catch(() => ({ code: 1, stdout: "", stderr: "" }));
  const isGit = rev.code === 0 && rev.stdout.trim() === "true";
  const hp = isGit ? await host.git(["config", "--get", "core.hooksPath"]).catch(() => null) : null;
  const hooksPath = hp && hp.code === 0 ? hp.stdout.trim() : "";

  let ciGuess: CiProvider = "off";
  if (files.some((f) => f.startsWith(".github/workflows/")) || set.has(".github/dependabot.yml")) ciGuess = "github";
  else if (set.has(".gitlab-ci.yml")) ciGuess = "gitlab";
  else if (set.has("Jenkinsfile")) ciGuess = "jenkins";

  const gitlab = content[".gitlab-ci.yml"] ?? "";
  const gitlabHasInclude = /^include\s*:/m.test(gitlab.replace(/# >>> ai-rulebook[\s\S]*?# <<< ai-rulebook/g, ""));

  return {
    stacks,
    spring: javaModules.some((m) => m.spring),
    javaModules,
    jsModules: jsFinal,
    isGit,
    hooksPath,
    husky: files.some((f) => f.startsWith(".husky/")),
    localPreCommit: content[".git/hooks/pre-commit"] != null,
    ciGuess,
    gitlabHasInclude,
    fileCount: files.length,
  };
}
