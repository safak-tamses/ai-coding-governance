// The only things the core needs from an IDE. VS Code implements this in Node (extension host),
// IntelliJ implements it in Java; the webview reaches either through a message bridge.

export interface HostInfo {
  ide: "vscode" | "intellij" | "browser";
  lang: string;
  workspace: string | null;
  version: string;
  theme?: "dark" | "light";
  colors?: Record<string, string>;
}

export interface GitResult {
  code: number;
  stdout: string;
  stderr: string;
}

export interface WriteRequest {
  path: string;
  content: string;
  executable?: boolean;
}

export interface Host {
  info(): Promise<HostInfo>;
  /** Workspace-relative POSIX paths of files (not directories), skipping build/vendor folders. */
  listFiles(maxDepth: number, maxEntries: number): Promise<string[]>;
  /** null for files that do not exist. Paths are workspace-relative. */
  readFiles(paths: string[]): Promise<Record<string, string | null>>;
  writeFiles(files: WriteRequest[]): Promise<void>;
  deleteFiles(paths: string[]): Promise<void>;
  /** Restricted to `git rev-parse …` and `git config [--get] core.hooksPath …`. */
  git(args: string[]): Promise<GitResult>;
  openFile(path: string): Promise<void>;
  openUrl(url: string): Promise<void>;
  copy(text: string): Promise<void>;
  pickFile(title: string): Promise<{ name: string; content: string } | null>;
  saveFile(defaultName: string, content: string): Promise<string | null>;
  notify(message: string, kind: "info" | "warn" | "error"): Promise<void>;
}

export const HOST_METHODS = [
  "info",
  "listFiles",
  "readFiles",
  "writeFiles",
  "deleteFiles",
  "git",
  "openFile",
  "openUrl",
  "copy",
  "pickFile",
  "saveFile",
  "notify",
] as const;

/** Rejects absolute paths and parent traversal; returns a normalized POSIX relative path. */
export function safeRelative(p: string): string {
  const norm = p.replace(/\\/g, "/").replace(/^\.\/+/, "");
  if (!norm || norm.startsWith("/") || /^[a-zA-Z]:/.test(norm) || norm.split("/").some((s) => s === "..")) {
    throw new Error(`Path outside the workspace: ${p}`);
  }
  return norm;
}

/** Validates git arguments so a host never runs anything but these read/config calls. */
export function allowedGit(args: string[]): boolean {
  if (args[0] === "rev-parse") return args.every((a) => /^(rev-parse|--is-inside-work-tree|--show-toplevel|--git-dir)$/.test(a));
  if (args[0] === "config") {
    const rest = args.slice(1).filter((a) => a !== "--get" && a !== "--local" && a !== "--unset");
    return rest[0] === "core.hooksPath" && rest.length <= 2 && (rest[1] === undefined || /^[\w./-]+$/.test(rest[1]));
  }
  return false;
}
