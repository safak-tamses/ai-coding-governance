// Shared types for the AI Rulebook core. The core is pure TypeScript: it runs inside the
// webview UI (VS Code and IntelliJ/JCEF) and inside the VS Code extension host for auto-sync.

export type Stack = "java" | "react" | "typescript" | "javascript";
export type RuleStack = "general" | Stack;
export type Category = "architecture" | "security" | "errors" | "quality" | "testing" | "api" | "ui" | "style";

/**
 * design     = needs judgement while writing code → goes to the model (always / scoped / on demand)
 * mechanical = a linter or Sonar finds and/or fixes it → never sent to the model (0 tokens)
 */
export type RuleKind = "design" | "mechanical";

export interface Rule {
  id: string;
  stack: RuleStack;
  category: Category;
  kind: RuleKind;
  /** 3 = most important / most often violated by AI assistants */
  priority: 1 | 2 | 3;
  /** Instruction exactly as the model will read it. Short and imperative. */
  text: string;
  /** Tools that check this rule, shown in the UI (e.g. "Sonar S1481 · ESLint no-unused-vars"). */
  enforcedBy?: string;
  /** Only applies to Spring projects. */
  spring?: boolean;
  defaultOn?: boolean;
  custom?: boolean;
}

/** Where the optimizer puts an enabled rule. */
export type Placement = "always" | "scoped" | "onDemand" | "tool";

export type CiProvider = "off" | "github" | "gitlab" | "jenkins";
export type PrecommitMode = "off" | "warn" | "block";

export interface RulebookConfig {
  version: 1;
  stacks: Stack[];
  spring: boolean;
  /** Overrides of catalog defaults: id → on/off. */
  enabled: Record<string, boolean>;
  custom: Rule[];
  /** Maximum number of rules sent with every request. */
  budget: number;
  outputs: { copilot: boolean; claude: boolean; ideSettings: boolean; agentsMd: boolean };
  audit: { claudeHook: boolean };
  precommit: PrecommitMode;
  ci: { provider: CiProvider; projectKey: string; moduleKeys: Record<string, string> };
  autoSync: boolean;
  profileName?: string;
}

export interface JavaModule {
  dir: string; // "" = repository root
  build: "maven" | "gradle";
  wrapper: boolean;
  spotless: boolean;
  checkstyle: boolean;
  javaVersion: string;
  spring: boolean;
}

export interface JsModule {
  dir: string;
  eslint: boolean;
  prettier: boolean;
  typescript: boolean;
  react: boolean;
  pm: "npm" | "yarn" | "pnpm";
}

export interface Detection {
  stacks: Stack[];
  spring: boolean;
  javaModules: JavaModule[];
  jsModules: JsModule[];
  isGit: boolean;
  hooksPath: string; // current core.hooksPath ("" = default)
  husky: boolean;
  localPreCommit: boolean; // .git/hooks/pre-commit exists (local, untracked hook)
  ciGuess: CiProvider;
  gitlabHasInclude: boolean;
  fileCount: number;
}

export type Layer = "copilot" | "claude" | "ide" | "audit" | "precommit" | "ci" | "other";

export interface JsonPatch {
  path: (string | number)[];
  value: unknown;
}

interface OutputBase {
  id: string;
  layer: Layer;
  path: string;
  label?: string;
}
export interface FileOutput extends OutputBase {
  kind: "file";
  content: string;
  executable?: boolean;
}
export interface BlockOutput extends OutputBase {
  kind: "block";
  content: string;
  style: "html" | "hash";
  where: "top" | "bottom";
  /** Text placed above the block when the file has to be created (e.g. a shebang). */
  newFilePrefix?: string;
  executable?: boolean;
}
export interface JsonOutput extends OutputBase {
  kind: "json";
  patches: (current: any) => JsonPatch[];
}
export interface GitOutput extends OutputBase {
  kind: "git";
  key: "core.hooksPath";
  value: string;
}
/** Something the tool cannot do safely by itself; the UI shows a copy button. */
export interface ManualOutput extends OutputBase {
  kind: "manual";
  text: string;
  hint: string;
}
export type Output = FileOutput | BlockOutput | JsonOutput | GitOutput | ManualOutput;

export type OutputState = "ok" | "missing" | "outdated" | "modified" | "obsolete" | "error" | "manual";

export interface OutputStatus {
  output: Output;
  state: OutputState;
  detail?: string;
  /** Current text of the target file (null = missing). */
  current?: string | null;
}

export interface TokenReport {
  always: number;
  scoped: Partial<Record<Stack | "general", number>>;
  onDemand: number;
  toolRules: number;
  /** Tokens per request if every enabled rule were sent every time. */
  baseline: number;
}

export interface PlacedRule {
  rule: Rule;
  enabled: boolean;
  placement: Placement | "off";
}

export interface Plan {
  rules: PlacedRule[];
  statuses: OutputStatus[];
  tokens: TokenReport;
  pending: number;
  modified: number;
}

export interface StateFile {
  version: 1;
  /** path → hash of what AI Rulebook last wrote (whole file, or managed block body). */
  files: Record<string, string>;
  blocks: Record<string, string>;
}

export interface AuditEntry {
  ts: string;
  agent: string;
  tool: string;
  file: string;
}
