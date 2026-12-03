// Node implementation of the file-system part of Host. Used by the VS Code extension and the self-test.
import { execFile } from "node:child_process";
import { promises as fs } from "node:fs";
import * as path from "node:path";
import { allowedGit, safeRelative, type GitResult, type Host, type HostInfo, type WriteRequest } from "../core/host";

const SKIP_DIRS = new Set([
  ".git", "node_modules", "target", "build", "dist", "out", ".idea", ".gradle", ".next", ".nuxt",
  "coverage", "vendor", ".venv", "venv", "__pycache__", ".turbo", ".cache", "bin", "obj", ".mvn",
]);

export class FsHost implements Host {
  constructor(public readonly root: string) {}

  private abs(p: string): string {
    return path.join(this.root, ...safeRelative(p).split("/"));
  }

  async info(): Promise<HostInfo> {
    return { ide: "browser", lang: "en", workspace: path.basename(this.root), version: "1.0.0" };
  }

  async listFiles(maxDepth: number, maxEntries: number): Promise<string[]> {
    const out: string[] = [];
    const walk = async (dir: string, rel: string, d: number): Promise<void> => {
      if (out.length >= maxEntries) return;
      let entries: import("node:fs").Dirent[];
      try {
        entries = await fs.readdir(dir, { withFileTypes: true });
      } catch {
        return;
      }
      for (const e of entries) {
        if (out.length >= maxEntries) return;
        const r = rel ? `${rel}/${e.name}` : e.name;
        if (e.isDirectory()) {
          if (!SKIP_DIRS.has(e.name) && d < maxDepth) await walk(path.join(dir, e.name), r, d + 1);
        } else if (e.isFile()) {
          out.push(r);
        }
      }
    };
    await walk(this.root, "", 0);
    return out;
  }

  async readFiles(paths: string[]): Promise<Record<string, string | null>> {
    const res: Record<string, string | null> = {};
    await Promise.all(
      paths.map(async (p) => {
        try {
          const st = await fs.stat(this.abs(p));
          res[p] = st.isFile() && st.size < 2_000_000 ? await fs.readFile(this.abs(p), "utf8") : null;
        } catch {
          res[p] = null;
        }
      })
    );
    return res;
  }

  async writeFiles(files: WriteRequest[]): Promise<void> {
    for (const f of files) {
      const a = this.abs(f.path);
      await fs.mkdir(path.dirname(a), { recursive: true });
      await fs.writeFile(a, f.content, "utf8");
      if (f.executable) await fs.chmod(a, 0o755).catch(() => undefined);
    }
  }

  async deleteFiles(paths: string[]): Promise<void> {
    for (const p of paths) {
      const a = this.abs(p);
      await fs.rm(a, { force: true });
      // Remove now-empty parent folders we created (e.g. .claude/skills/rulebook-java).
      let dir = path.dirname(a);
      while (dir.startsWith(this.root) && dir !== this.root) {
        try {
          await fs.rmdir(dir);
        } catch {
          break;
        }
        dir = path.dirname(dir);
      }
    }
  }

  git(args: string[]): Promise<GitResult> {
    if (!allowedGit(args)) return Promise.resolve({ code: 1, stdout: "", stderr: "git command not allowed" });
    return new Promise((resolve) => {
      execFile("git", args, { cwd: this.root, timeout: 10_000 }, (err, stdout, stderr) => {
        const code = err ? (typeof (err as any).code === "number" ? (err as any).code : 1) : 0;
        resolve({ code, stdout: String(stdout), stderr: String(stderr || (err && !stderr ? err.message : "")) });
      });
    });
  }

  async openFile(_path: string): Promise<void> {}
  async openUrl(_url: string): Promise<void> {}
  async copy(_text: string): Promise<void> {}
  async pickFile(_title: string): Promise<{ name: string; content: string } | null> {
    return null;
  }
  async saveFile(_name: string, _content: string): Promise<string | null> {
    return null;
  }
  async notify(_message: string, _kind: "info" | "warn" | "error"): Promise<void> {}
}
