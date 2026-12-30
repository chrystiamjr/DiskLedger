#!/usr/bin/env node
import { execFileSync, spawn } from "node:child_process";
import {
  existsSync,
  mkdirSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync
} from "node:fs";
import http from "node:http";
import { extname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { acceptanceStatus, readContract } from "./contract.mjs";

const MIME = {
  ".html": "text/html; charset=utf-8",
  ".js": "application/javascript; charset=utf-8",
  ".mjs": "application/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".json": "application/json; charset=utf-8"
};

const BROWSER_DIR = resolve(fileURLToPath(new URL("./browser", import.meta.url)));

const VERIFY_SCENARIOS = [
  { mode: "ai-verify", scenario: "bad-path", label: "AI/LLM radar", resultKey: "aiRadar" },
  { mode: "runtime-verify", scenario: "bad-path", label: "Container/Xcode guided", resultKey: "runtimeGuided" },
  { mode: "pkg-verify", scenario: "bad-path", label: "Package stores/worktrees", resultKey: "pkgWorktree" },
  { mode: "history-verify", scenario: "happy-path", label: "History diff", resultKey: "historyDiff" }
];

const EXTRA_SCREENSHOTS = [
  { mode: "ai-hf", scenario: "bad-path", file: "ui-ai-hf.png" },
  { mode: "ai-ollama", scenario: "bad-path", file: "ui-ai-ollama.png" }
];

function findChromeBinary() {
  const candidates = [
    process.env.CHROME_BIN,
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
    "/Applications/Chromium.app/Contents/MacOS/Chromium",
    "/usr/bin/google-chrome",
    "/usr/bin/chromium"
  ].filter(Boolean);
  for (const c of candidates) {
    if (existsSync(c)) return c;
  }
  return null;
}

function buildShimScript(fixture, mode) {
  const payload = JSON.stringify({ fixture, mode }).replace(/</g, "\\u003c");
  return `<script>window.__E2E_CONFIG__ = ${payload};</script><script type="module" src="/__e2e/boot.mjs"></script>`;
}

function startFixtureServer(distDir, scenarioFixtures) {
  return new Promise((resolveServer) => {
    let latestVerifyResult = null;
    const server = http.createServer((req, res) => {
      const url = new URL(req.url || "/", "http://127.0.0.1");
      if (req.method === "POST" && url.pathname === "/__e2e_result") {
        let body = "";
        req.on("data", (chunk) => {
          body += chunk.toString();
        });
        req.on("end", () => {
          try {
            latestVerifyResult = JSON.parse(body);
          } catch (err) {
            latestVerifyResult = { ok: false, errors: [String(err)] };
          }
          res.writeHead(200, { "Content-Type": MIME[".json"] });
          res.end('{"received":true}');
        });
        return;
      }
      if (url.pathname === "/" || url.pathname === "/index.html") {
        const scenario = url.searchParams.get("scenario") || "happy-path";
        const mode = url.searchParams.get("mode") || "overview";
        const fixture = scenarioFixtures[scenario] || { homeDir: "/Users/test", observations: [], quarantine: [] };
        const html = readFileSync(join(distDir, "index.html"), "utf8").replace(
          "<head>",
          `<head>${buildShimScript(fixture, mode)}`
        );
        res.writeHead(200, { "Content-Type": MIME[".html"] });
        res.end(html);
        return;
      }
      if (url.pathname.startsWith("/__e2e/")) {
        const rel = url.pathname.slice("/__e2e/".length);
        const modPath = resolve(BROWSER_DIR, rel);
        if (!modPath.startsWith(BROWSER_DIR + "/") || !existsSync(modPath)) {
          res.writeHead(404);
          res.end("not found");
          return;
        }
        res.writeHead(200, { "Content-Type": MIME[extname(modPath)] || "application/javascript" });
        res.end(readFileSync(modPath));
        return;
      }
      const filePath = join(distDir, url.pathname.replace(/^\/+/, ""));
      if (!existsSync(filePath)) {
        res.writeHead(404);
        res.end("not found");
        return;
      }
      res.writeHead(200, { "Content-Type": MIME[extname(filePath)] || "application/octet-stream" });
      res.end(readFileSync(filePath));
    });
    server.listen(0, "127.0.0.1", () => {
      const addr = server.address();
      resolveServer({
        server,
        port: addr.port,
        resetVerifyResult: () => {
          latestVerifyResult = null;
        },
        getVerifyResult: () => latestVerifyResult
      });
    });
  });
}

function captureScreenshot(chromeBin, url, outPath, tmpProfile) {
  return new Promise((resolveCapture, rejectCapture) => {
    const child = spawn(
      chromeBin,
      [
        "--headless=new",
        "--disable-gpu",
        "--no-sandbox",
        "--hide-scrollbars",
        `--user-data-dir=${tmpProfile}`,
        "--window-size=1280,820",
        "--virtual-time-budget=2500",
        `--screenshot=${outPath}`,
        url
      ],
      { stdio: ["ignore", "pipe", "pipe"] }
    );
    let stderr = "";
    child.stderr.on("data", (chunk) => {
      stderr += chunk.toString();
    });
    const timer = setTimeout(() => {
      child.kill("SIGKILL");
      rejectCapture(new Error(`Headless screenshot timed out for ${url}`));
    }, 25000);
    child.on("error", (err) => {
      clearTimeout(timer);
      rejectCapture(err);
    });
    child.on("exit", (code) => {
      clearTimeout(timer);
      if (code !== 0 || !existsSync(outPath)) {
        rejectCapture(new Error(`Headless screenshot failed (${code}): ${stderr}`));
      } else {
        resolveCapture();
      }
    });
  });
}

function walkRelativeFiles(baseDir, currentDir = baseDir) {
  const out = [];
  for (const entry of readdirSync(currentDir, { withFileTypes: true })) {
    const full = join(currentDir, entry.name);
    if (entry.isDirectory()) {
      out.push(...walkRelativeFiles(baseDir, full));
    } else {
      out.push(relative(baseDir, full).replace(/\\/g, "/"));
    }
  }
  return out.sort();
}

function renderOfflineIndexHtml(report, contract) {
  const cards = contract.scenarios
    .map((s) => {
      const res = report.cases.find((c) => c.id === s.id);
      return `<section class="card">
        <h2>${s.id} — <span>${res?.status ?? "pending"}</span> (observed: <code>${res?.observed ?? "n/a"}</code>)</h2>
        <p><strong>Criterion:</strong> ${s.criterion}</p>
        <p><strong>Expected:</strong> ${s.expected}</p>
        <div class="shots">
          <figure><img src="scenarios/${s.id}/ui-overview.png" alt="${s.id} overview" /><figcaption>Overview + ? Cores</figcaption></figure>
          <figure><img src="scenarios/${s.id}/ui-critical.png" alt="${s.id} critical" /><figcaption>Critical Warning Inspector</figcaption></figure>
        </div>
      </section>`;
    })
    .join("\n");

  return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<title>DiskLedger E2E Acceptance Evidence (${report.ticket})</title>
<style>
  body { font-family: -apple-system, BlinkMacSystemFont, sans-serif; margin: 24px; background: #141416; color: #f5f5f7; }
  h1, h2 { margin-top: 0; }
  .meta { color: #a1a1a6; font-family: ui-monospace, monospace; font-size: 13px; margin-bottom: 20px; }
  .card { background: #1f1f22; border: 1px solid #38383a; border-radius: 10px; padding: 16px; margin-bottom: 18px; }
  .shots { display: grid; grid-template-columns: 1fr 1fr; gap: 14px; margin-top: 12px; }
  figure { margin: 0; }
  img { width: 100%; border-radius: 6px; border: 1px solid #38383a; }
  figcaption { font-size: 12px; color: #a1a1a6; margin-top: 6px; }
</style>
</head>
<body>
  <h1>DiskLedger E2E Acceptance — ${report.ticket} (${report.status})</h1>
  <div class="meta">Journey: ${report.journey} (Tier ${report.tier}) · Head: ${report.head_sha} · Run: ${report.ci_run_id}#${report.ci_run_attempt}</div>
  ${cards}
</body>
</html>\n`;
}

function parseArgs(argv) {
  const opts = { out: "/tmp/diskledger-e2e", allowDirty: false };
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === "--out") opts.out = argv[++i] ?? opts.out;
    else if (argv[i] === "--allow-dirty") opts.allowDirty = true;
  }
  return opts;
}

async function main() {
  const opts = parseArgs(process.argv.slice(2));
  const root = process.cwd();
  const outDir = resolve(opts.out);
  const evidenceDir = join(outDir, "evidence");
  rmSync(evidenceDir, { recursive: true, force: true });
  mkdirSync(evidenceDir, { recursive: true });

  const headSha = execFileSync("git", ["rev-parse", "HEAD"], { encoding: "utf8" }).trim();
  const dirty = execFileSync("git", ["status", "--porcelain"], { encoding: "utf8" }).trim().length > 0;
  if (dirty && !opts.allowDirty) {
    throw new Error("Refusing to generate acceptance evidence on a dirty working tree.");
  }

  // Build compiled Svelte bundle into an isolated temp directory so git working tree stays clean.
  const distDir = join(outDir, "frontend-dist");
  rmSync(distDir, { recursive: true, force: true });
  execFileSync("pnpm", ["exec", "vite", "build", "--outDir", distDir, "--emptyOutDir"], {
    cwd: join(root, "frontend"),
    stdio: "inherit"
  });

  // Run real Go E2E driver for happy-path and bad-path scenarios.
  execFileSync("go", ["run", "./cmd/e2e-driver", "--out", evidenceDir], {
    cwd: root,
    stdio: "inherit"
  });

  const driverSummary = JSON.parse(readFileSync(join(evidenceDir, "driver-summary.json"), "utf8"));
  const resolved = readContract();

  const chromeBin = findChromeBinary();
  if (!chromeBin) {
    throw new Error("Google Chrome / Chromium binary not found for UI screenshot capture.");
  }

  const scenarioFixtures = {};
  for (const s of resolved.contract.scenarios) {
    const obsPath = join(evidenceDir, "scenarios", s.id, "observations.json");
    scenarioFixtures[s.id] = JSON.parse(readFileSync(obsPath, "utf8"));
  }

  const { server, port, resetVerifyResult, getVerifyResult } = await startFixtureServer(distDir, scenarioFixtures);
  const tmpProfile = join(outDir, ".chrome-profile");
  const aiEvidenceDir = join(outDir, "ai-radar-evidence");
  mkdirSync(tmpProfile, { recursive: true });
  mkdirSync(aiEvidenceDir, { recursive: true });
  const verifyResults = {};
  try {
    for (const s of resolved.contract.scenarios) {
      const scenDir = join(evidenceDir, "scenarios", s.id);
      await captureScreenshot(
        chromeBin,
        `http://127.0.0.1:${port}/?scenario=${encodeURIComponent(s.id)}&mode=overview`,
        join(scenDir, "ui-overview.png"),
        join(tmpProfile, `${s.id}-overview`)
      );
      await captureScreenshot(
        chromeBin,
        `http://127.0.0.1:${port}/?scenario=${encodeURIComponent(s.id)}&mode=critical`,
        join(scenDir, "ui-critical.png"),
        join(tmpProfile, `${s.id}-critical`)
      );
    }

    for (const v of VERIFY_SCENARIOS) {
      resetVerifyResult();
      await captureScreenshot(
        chromeBin,
        `http://127.0.0.1:${port}/?scenario=${encodeURIComponent(v.scenario)}&mode=${encodeURIComponent(v.mode)}`,
        join(aiEvidenceDir, `ui-${v.mode}-final.png`),
        join(tmpProfile, v.mode)
      );
      const res = getVerifyResult();
      verifyResults[v.resultKey] = res;
      writeFileSync(
        join(aiEvidenceDir, `${v.mode}-result.json`),
        JSON.stringify(res, null, 2) + "\n"
      );
      if (!res?.ok) {
        throw new Error(`${v.label} UI verification failed: ${JSON.stringify(res)}`);
      }
    }

    for (const shot of EXTRA_SCREENSHOTS) {
      await captureScreenshot(
        chromeBin,
        `http://127.0.0.1:${port}/?scenario=${encodeURIComponent(shot.scenario)}&mode=${encodeURIComponent(shot.mode)}`,
        join(aiEvidenceDir, shot.file),
        join(tmpProfile, shot.mode)
      );
    }
  } finally {
    server.close();
    rmSync(tmpProfile, { recursive: true, force: true });
  }

  const ciRun = {
    id: process.env.GITHUB_RUN_ID || "local",
    run_attempt: process.env.GITHUB_RUN_ATTEMPT || "1"
  };

  const report = {
    schema_version: 1,
    ticket: resolved.contract.ticket,
    journey: resolved.contract.journey,
    tier: resolved.tier,
    head_sha: headSha,
    dirty,
    ci_run_id: String(ciRun.id),
    ci_run_attempt: String(ciRun.run_attempt),
    generated_at: new Date().toISOString(),
    status: driverSummary.status,
    cases: driverSummary.cases
  };

  writeFileSync(join(evidenceDir, "contract.json"), JSON.stringify(resolved.contract, null, 2) + "\n");
  writeFileSync(join(evidenceDir, "journeys.json"), JSON.stringify(resolved.catalog, null, 2) + "\n");
  writeFileSync(join(evidenceDir, "divergence.json"), JSON.stringify([], null, 2) + "\n");
  writeFileSync(join(evidenceDir, "report.json"), JSON.stringify(report, null, 2) + "\n");
  writeFileSync(join(evidenceDir, "index.html"), renderOfflineIndexHtml(report, resolved.contract));

  const files = walkRelativeFiles(evidenceDir);
  const verdict = acceptanceStatus(report, headSha, ciRun, files, resolved);
  console.log(
    JSON.stringify(
      {
        evidenceDir,
        verdict,
        filesCount: files.length,
        aiRadarUiChecks: verifyResults.aiRadar?.checks ?? null,
        aiRadarCopiedCommands: verifyResults.aiRadar?.copiedCommands ?? [],
        runtimeGuidedUiChecks: verifyResults.runtimeGuided?.checks ?? null,
        runtimeGuidedCopiedCommands: verifyResults.runtimeGuided?.copiedCommands ?? [],
        pkgWorktreeUiChecks: verifyResults.pkgWorktree?.checks ?? null,
        pkgWorktreeCopiedCommands: verifyResults.pkgWorktree?.copiedCommands ?? [],
        historyDiffUiChecks: verifyResults.historyDiff?.checks ?? null
      },
      null,
      2
    )
  );
  if (verdict !== "passed" && !(dirty && opts.allowDirty)) {
    throw new Error(`Acceptance contract verdict is "${verdict}", expected "passed".`);
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().catch((err) => {
    console.error(err);
    process.exit(1);
  });
}
