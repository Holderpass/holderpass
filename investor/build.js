import { build } from "esbuild";
import { copyFileSync, cpSync, mkdirSync, rmSync } from "node:fs";

rmSync("dist", { recursive: true, force: true });
mkdirSync("dist");
for (const file of ["index.html", "demo.html", "style.css"]) copyFileSync(file, `dist/${file}`);
cpSync("demo-contracts", "dist/contracts", { recursive: true });
await build({
  // The investor page and the demo are two separate bundles: neither carries the other's code.
  entryPoints: [{ in: "src/main.js", out: "app" }, { in: "src/demo/page.js", out: "demo" }],
  outdir: "dist",
  bundle: true,
  minify: true,
  format: "iife",
  platform: "browser",
  target: "es2022",
  legalComments: "linked",
});
