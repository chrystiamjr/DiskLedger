#!/usr/bin/env node
import { execFileSync, spawnSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { parseGoCoverTotal } from "./prepare-validation-baseline.mjs";

export function evaluateCoverage({
  scopeName,
  measuredPct,
  floorPct,
  allowRegression,
  tolerance = 0.05,
  baseline
}) {
  if (typeof measuredPct !== "number" || !Number.isFinite(measuredPct)) {
    return {
      status: "failed",
      reason: `${scopeName}: invalid coverage measurement`
    };
  }
  if (measuredPct + 1e-9 < floorPct) {
    return {
      status: "failed",
      measured_pct: measuredPct,
      floor_pct: floorPct,
      reason: `${scopeName}: coverage ${measuredPct.toFixed(2)}% is below floor ${floorPct.toFixed(2)}%`
    };
  }
  if (baseline && baseline.comparable && typeof baseline.statements_pct === "number") {
    const delta = Number((measuredPct - baseline.statements_pct).toFixed(2));
    if (!allowRegression && measuredPct + tolerance < baseline.statements_pct) {
      return {
        status: "failed",
        measured_pct: measuredPct,
        floor_pct: floorPct,
        baseline_pct: baseline.statements_pct,
        delta_pct: delta,
        reason: `${scopeName}: coverage regressed from ${baseline.statements_pct.toFixed(2)}% to ${measuredPct.toFixed(2)}% (delta ${delta}%)`
      };
    }
    return {
      status: "passed",
      measured_pct: measuredPct,
      floor_pct: floorPct,
      baseline_pct: baseline.statements_pct,
      delta_pct: delta
    };
  }
  return {
    status: "passed",
    measured_pct: measuredPct,
    floor_pct: floorPct,
    baseline_comparable: false,
    baseline_reason: baseline?.reason ?? "no baseline provided"
  };
}

export function scanDiffForSecrets(diffText, patterns) {
  const compiled = patterns.map((p) => ({ raw: p, regex: new RegExp(p) }));
  const findings = [];
  let currentFile = "";
  for (const line of String(diffText ?? "").split(/\r?\n/)) {
    if (line.startsWith("+++ b/")) {
      currentFile = line.slice(6);
      continue;
    }
    if (!line.startsWith("+") || line.startsWith("+++")) {
      continue;
    }
    if (currentFile === ".github/validation-policy.json" || currentFile.endsWith(".test.mjs")) {
      continue;
    }
    const content = line.slice(1);
    for (const pat of compiled) {
      if (pat.regex.test(content)) {
        findings.push({ file: currentFile, pattern: pat.raw });
      }
    }
  }
  return findings;
}

export function renderMarkdownSummary(report) {
  const lines = [
    "# DiskLedger Validation Report",
    "",
    `- **Status:** \`${report.status}\``,
    `- **Head SHA:** \`${report.head_sha}\``,
    `- **Base SHA:** \`${report.base_sha}\``,
    `- **Dirty tree:** \`${report.dirty}\``,
    `- **Generated at:** \`${report.generated_at}\``,
    "",
    "## Checks",
    "",
    "| Check | Status | Duration (ms) | Detail |",
    "| --- | --- | ---: | --- |"
  ];
  for (const [name, item] of Object.entries(report.checks)) {
    lines.push(
      `| \`${name}\` | \`${item.status}\` | ${item.duration_ms ?? 0} | ${String(item.detail ?? "").replace(/\|/g, "\\|")} |`
    );
  }
  lines.push("");
  return lines.join("\n");
}

function parseArgs(argv) {
  const opts = {
    base: "",
    baselineReport: "",
    out: "/tmp/diskledger-validation",
    allowDirty: false,
    strictTools: process.env.CI === "true",
    emitDist: process.env.CI === "true"
  };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--base") opts.base = argv[++i] ?? "";
    else if (a === "--baseline-report") opts.baselineReport = argv[++i] ?? "";
    else if (a === "--out") opts.out = argv[++i] ?? opts.out;
    else if (a === "--allow-dirty") opts.allowDirty = true;
    else if (a === "--strict-tools") opts.strictTools = true;
    else if (a === "--emit-dist") opts.emitDist = true;
  }
  return opts;
}

function runStep(cmd, args, cwd) {
  const start = Date.now();
  const res = spawnSync(cmd, args, {
    cwd,
    encoding: "utf8",
    maxBuffer: 20 * 1024 * 1024
  });
  return {
    ok: res.status === 0,
    code: res.status ?? 1,
    stdout: res.stdout ?? "",
    stderr: res.stderr ?? "",
    error: res.error ? res.error.message : "",
    duration_ms: Date.now() - start
  };
}

function hasBinary(name) {
  const res = spawnSync("which", [name], { encoding: "utf8" });
  return res.status === 0;
}

function collectTestFiles(dir) {
  const out = [];
  if (!existsSync(dir)) return out;
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, entry.name);
    if (entry.isDirectory()) {
      out.push(...collectTestFiles(full));
    } else if (entry.isFile() && entry.name.endsWith(".test.mjs")) {
      out.push(full);
    }
  }
  return out.sort();
}

function main() {
  const opts = parseArgs(process.argv.slice(2));
  const root = process.cwd();
  const outDir = resolve(opts.out);
  const logsDir = join(outDir, "logs");
  mkdirSync(logsDir, { recursive: true });

  const policy = JSON.parse(readFileSync(join(root, ".github", "validation-policy.json"), "utf8"));
  const headSha = execFileSync("git", ["rev-parse", "HEAD"], { encoding: "utf8" }).trim();
  const baseSha = opts.base
    ? execFileSync("git", ["rev-parse", opts.base], { encoding: "utf8" }).trim()
    : execFileSync("git", ["rev-parse", "HEAD~1"], { encoding: "utf8" }).trim();

  const dirtyOut = execFileSync("git", ["status", "--porcelain"], { encoding: "utf8" }).trim();
  const dirty = dirtyOut.length > 0;
  if (dirty && !opts.allowDirty) {
    console.error("Refusing to run validation on dirty working tree (pass --allow-dirty for local dev):");
    console.error(dirtyOut);
    process.exit(1);
  }

  let baseline = null;
  if (opts.baselineReport) {
    baseline = JSON.parse(readFileSync(resolve(opts.baselineReport), "utf8"));
    if (baseline.base_sha && baseline.base_sha !== baseSha) {
      console.error(
        `Baseline report base_sha (${baseline.base_sha}) does not match requested base (${baseSha}).`
      );
      process.exit(1);
    }
  }

  const checks = {};
  const recordLog = (name, text) => {
    writeFileSync(join(logsDir, `${name}.log`), text);
  };

  // 1. go_format
  {
    const res = runStep("gofmt", ["-l", "."], root);
    const unformatted = res.stdout.trim();
    const ok = res.ok && unformatted === "";
    recordLog("go_format", unformatted || "clean\n");
    checks.go_format = {
      status: ok ? "passed" : "failed",
      duration_ms: res.duration_ms,
      detail: ok ? "all Go files formatted" : `unformatted: ${unformatted.replace(/\n/g, ", ")}`
    };
  }

  // 2. go_vet
  {
    const res = runStep("go", ["vet", "./..."], root);
    recordLog("go_vet", res.stdout + res.stderr);
    checks.go_vet = {
      status: res.ok ? "passed" : "failed",
      duration_ms: res.duration_ms,
      detail: res.ok ? "0 vet issues" : `exit ${res.code}`
    };
  }

  // 3. go_lint
  {
    if (!hasBinary("golangci-lint")) {
      checks.go_lint = {
        status: opts.strictTools ? "failed" : "skipped",
        duration_ms: 0,
        detail: opts.strictTools
          ? "golangci-lint is required in CI/strict mode"
          : "golangci-lint not installed locally (enforced in CI)"
      };
    } else {
      const res = runStep("golangci-lint", ["run"], root);
      recordLog("go_lint", res.stdout + res.stderr);
      checks.go_lint = {
        status: res.ok ? "passed" : "failed",
        duration_ms: res.duration_ms,
        detail: res.ok ? "0 lint issues" : `exit ${res.code}`
      };
    }
  }

  // 4. go_test_coverage
  {
    const coverFile = join(outDir, "go-coverage.out");
    const res = runStep(
      "go",
      ["test", "-race", "-count=1", `-coverprofile=${coverFile}`, policy.scopes.go_core.packages],
      root
    );
    let detail = `exit ${res.code}`;
    let status = "failed";
    let metrics = {};
    if (res.ok) {
      const funcRes = runStep("go", ["tool", "cover", "-func", coverFile], root);
      recordLog("go_test_coverage", res.stdout + res.stderr + "\n" + funcRes.stdout);
      const pct = parseGoCoverTotal(funcRes.stdout);
      metrics = evaluateCoverage({
        scopeName: "go_core",
        measuredPct: pct,
        floorPct: policy.scopes.go_core.coverage_floor,
        allowRegression: policy.scopes.go_core.allow_regression,
        tolerance: policy.scopes.go_core.regression_tolerance,
        baseline: baseline?.scopes?.go_core
      });
      status = metrics.status;
      detail =
        metrics.reason ||
        `${metrics.measured_pct.toFixed(1)}% statements (floor ${metrics.floor_pct}%${
          metrics.baseline_pct != null ? `, base ${metrics.baseline_pct.toFixed(1)}%` : ""
        })`;
    } else {
      recordLog("go_test_coverage", res.stdout + res.stderr);
    }
    checks.go_test_coverage = { status, duration_ms: res.duration_ms, detail, ...metrics };
  }

  // 5. frontend_lint
  const feDir = join(root, policy.scopes.frontend_lib.directory);
  {
    const res = runStep("pnpm", ["lint"], feDir);
    recordLog("frontend_lint", res.stdout + res.stderr);
    checks.frontend_lint = {
      status: res.ok ? "passed" : "failed",
      duration_ms: res.duration_ms,
      detail: res.ok ? "0 eslint issues" : `exit ${res.code}`
    };
  }

  // 6. frontend_typecheck
  {
    const res = runStep("pnpm", ["check"], feDir);
    recordLog("frontend_typecheck", res.stdout + res.stderr);
    checks.frontend_typecheck = {
      status: res.ok ? "passed" : "failed",
      duration_ms: res.duration_ms,
      detail: res.ok ? "0 svelte-check errors" : `exit ${res.code}`
    };
  }

  // 7. frontend_test_coverage
  {
    const res = runStep("pnpm", ["test:coverage"], feDir);
    recordLog("frontend_test_coverage", res.stdout + res.stderr);
    let status = "failed";
    let detail = `exit ${res.code}`;
    let metrics = {};
    if (res.ok) {
      const summaryPath = join(feDir, "coverage", "coverage-summary.json");
      const summary = JSON.parse(readFileSync(summaryPath, "utf8"));
      const pct = summary?.total?.statements?.pct;
      metrics = evaluateCoverage({
        scopeName: "frontend_lib",
        measuredPct: pct,
        floorPct: policy.scopes.frontend_lib.coverage_floor,
        allowRegression: policy.scopes.frontend_lib.allow_regression,
        tolerance: policy.scopes.frontend_lib.regression_tolerance,
        baseline: baseline?.scopes?.frontend_lib
      });
      status = metrics.status;
      detail =
        metrics.reason ||
        `${metrics.measured_pct.toFixed(1)}% statements (floor ${metrics.floor_pct}%${
          metrics.baseline_pct != null ? `, base ${metrics.baseline_pct.toFixed(1)}%` : ""
        })`;
    }
    checks.frontend_test_coverage = { status, duration_ms: res.duration_ms, detail, ...metrics };
  }

  // 8. frontend_build
  {
    const buildArgs = opts.emitDist
      ? ["build"]
      : ["exec", "vite", "build", "--outDir", join(outDir, "frontend-dist"), "--emptyOutDir"];
    const res = runStep("pnpm", buildArgs, feDir);
    recordLog("frontend_build", res.stdout + res.stderr);
    checks.frontend_build = {
      status: res.ok ? "passed" : "failed",
      duration_ms: res.duration_ms,
      detail: res.ok ? "vite production bundle built" : `exit ${res.code}`
    };
  }

  // 8b. translation_parity
  {
    const res = runStep(process.execPath, [join(root, "scripts", "check-translations.mjs")], root);
    recordLog("translation_parity", res.stdout + res.stderr);
    checks.translation_parity = {
      status: res.ok ? "passed" : "failed",
      duration_ms: res.duration_ms,
      detail: res.ok ? res.stdout.trim() : `exit ${res.code}`
    };
  }

  // 9. process_tests
  {
    const testFiles = collectTestFiles(join(root, "scripts"));
    if (testFiles.length === 0) {
      checks.process_tests = { status: "passed", duration_ms: 0, detail: "no script tests" };
    } else {
      const res = runStep(process.execPath, ["--test", ...testFiles], root);
      recordLog("process_tests", res.stdout + res.stderr + (res.error ? `\nerror: ${res.error}\n` : ""));
      checks.process_tests = {
        status: res.ok ? "passed" : "failed",
        duration_ms: res.duration_ms,
        detail: res.ok
          ? `${testFiles.length} test file(s) passed`
          : `exit ${res.code}${res.error ? ` (${res.error})` : ""}`
      };
    }
  }

  // 10. diff_hygiene
  {
    const start = Date.now();
    const wsRes = runStep("git", ["diff", "--check", `${baseSha}..HEAD`], root);
    const diffRes = runStep("git", ["diff", `${baseSha}..HEAD`, "--", ":!frontend/pnpm-lock.yaml"], root);
    const secretFindings = scanDiffForSecrets(diffRes.stdout, policy.secrets_offline_patterns);
    const ok = wsRes.ok && secretFindings.length === 0;
    recordLog(
      "diff_hygiene",
      `whitespace:\n${wsRes.stdout}${wsRes.stderr}\nsecrets:\n${JSON.stringify(secretFindings, null, 2)}\n`
    );
    checks.diff_hygiene = {
      status: ok ? "passed" : "failed",
      duration_ms: Date.now() - start,
      detail: ok
        ? "clean whitespace and 0 secret hits"
        : `whitespace=${wsRes.ok ? "ok" : "fail"}, secret_hits=${secretFindings.length}`
    };
  }

  const requiredFailed = policy.checks.required.filter(
    (name) => !checks[name] || checks[name].status === "failed"
  );
  const report = {
    schema_version: 1,
    repository: policy.repository,
    status: requiredFailed.length === 0 ? "passed" : "failed",
    head_sha: headSha,
    base_sha: baseSha,
    dirty,
    generated_at: new Date().toISOString(),
    checks
  };

  writeFileSync(join(outDir, "validation-report.json"), JSON.stringify(report, null, 2) + "\n");
  writeFileSync(join(outDir, "validation-report.md"), renderMarkdownSummary(report));

  console.log(renderMarkdownSummary(report));
  if (report.status !== "passed") {
    console.error(`Validation failed on: ${requiredFailed.join(", ")}`);
    process.exit(1);
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
