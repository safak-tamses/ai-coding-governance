// Builds the shared web UI (one self-contained HTML file used by VS Code and IntelliJ),
// the VS Code extension and the self-test.
const esbuild = require("esbuild");
const fs = require("fs");
const path = require("path");

const production = process.argv.includes("--production");
const watch = process.argv.includes("--watch");
const testOnly = process.argv.includes("--test");
const common = { bundle: true, minify: production, sourcemap: !production, logLevel: "info", mainFields: ["module", "main"] };

async function buildTest() {
  await esbuild.build({ ...common, minify: false, sourcemap: false, entryPoints: ["test/selftest.ts"], outfile: "dist-test/selftest.js", platform: "node", format: "cjs", target: "node18" });
}

async function buildWebui() {
  const r = await esbuild.build({ ...common, sourcemap: false, entryPoints: ["src/webui/main.ts"], write: false, platform: "browser", format: "iife", target: ["chrome110"] });
  const js = r.outputFiles[0].text.replace(/<\/script/gi, "<\\/script");
  const css = fs.readFileSync("src/webui/styles.css", "utf8");
  const tpl = fs.readFileSync("src/webui/index.html", "utf8");
  const html = tpl.replace("/*__CSS__*/", () => css).replace("/*__JS__*/", () => js);
  fs.mkdirSync("dist", { recursive: true });
  fs.writeFileSync("dist/webui.html", html);
  console.log(`webui.html ${(html.length / 1024).toFixed(0)} KB`);
}

async function buildExtension() {
  const opts = { ...common, entryPoints: ["src/vscode/extension.ts"], outfile: "dist/extension.js", platform: "node", format: "cjs", target: "node18", external: ["vscode"] };
  if (watch) {
    const ctx = await esbuild.context(opts);
    await ctx.watch();
  } else {
    await esbuild.build(opts);
  }
}

(async () => {
  if (testOnly) return buildTest();
  await buildWebui();
  await buildExtension();
})().catch((e) => {
  console.error(e);
  process.exit(1);
});
