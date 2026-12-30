#!/usr/bin/env node
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

export function parseGoCoverTotal(output) {
  const lines = String(output ?? "")
    .trim()
    .split(/\r?\n/);
  for (let i = lines.length - 1; i >= 0; i--) {
    const m = lines[i].match(/^total:\s+\(statements\)\s+([0-9]+(?:\.[0-9]+)?)%$/);
    if (m) {
      return Number.parseFloat(m[1]);
    }
  }
  return null;
}

function runCmd(cmd, args, cwd) {
  return execFileSync(cmd, args, {
    cwd,
    encoding: "utf8",
    stdio: ["ignore", "pipe", "pipe"]
  });
}

function readValidationPolicy(repoRoot) {
  const policyPath = join(repoRoot, ".github", "validation-policy.json");
  if (!existsSync(policyPath)) {
    return {
      goPackages: "./internal/...",
      frontendDir: "frontend"
    };
  }
  const policy = JSON.parse(readFileSync(policyPath, "utf8"));
  return {
    goPackages: policy?.scopes?.go_core?.packages || "./internal/...",
    frontendDir: policy?.scopes?.frontend_lib?.directory || "frontend"
  };
}

function measureGoCoverage(worktreeDir, outDir, goPackages) {
  const coverPath = join(outDir, "baseline-go-coverage.out");
  runCmd("go", ["test", "-count=1", `-coverprofile=${coverPath}`, goPackages], worktreeDir);
  const funcOut = runCmd("go", ["tool", "cover", "-func", coverPath], worktreeDir);
  const pct = parseGoCoverTotal(funcOut);
  if (pct == null) {
    throw new Error("Could not parse Go coverage total from baseline");
  }
  return { comparable: true, statements_pct: pct };
}

function measureFrontendCoverage(worktreeDir, frontendDir) {
  const feDir = join(worktreeDir, frontendDir);
  const pkgPath = join(feDir, "package.json");
  if (!existsSync(pkgPath)) {
    return { comparable: false, reason: "baseline has no frontend/package.json" };
  }
  const pkg = JSON.parse(readFileSync(pkgPath, "utf8"));
  if (!pkg.scripts?.["test:coverage"]) {
    return {
      comparable: false,
      reason: "baseline revision predates frontend test:coverage script"
    };
  }
  runCmd("pnpm", ["install", "--frozen-lockfile"], feDir);
  runCmd("pnpm", ["test:coverage"], feDir);
  const summaryPath = join(feDir, "coverage", "coverage-summary.json");
  if (!existsSync(summaryPath)) {
    return { comparable: false, reason: "coverage-summary.json not produced by baseline" };
  }
  const summary = JSON.parse(readFileSync(summaryPath, "utf8"));
  const pct = summary?.total?.statements?.pct;
  if (typeof pct !== "number" || !Number.isFinite(pct)) {
    return { comparable: false, reason: "invalid frontend coverage summary" };
  }
  return { comparable: true, statements_pct: pct };
}

function main() {
  const baseRef = process.argv[2];
  const outDirArg = process.argv[3];
  if (!baseRef || !outDirArg) {
    console.error("Usage: node scripts/prepare-validation-baseline.mjs <base-sha> <out-dir>");
    process.exit(2);
  }

  const outDir = resolve(outDirArg);
  const reportsDir = join(outDir, "reports");
  const worktreeDir = join(outDir, "worktree");
  mkdirSync(reportsDir, { recursive: true });

  const baseSha = runCmd("git", ["rev-parse", baseRef], process.cwd()).trim();
  if (existsSync(worktreeDir)) {
    try {
      runCmd("git", ["worktree", "remove", "--force", worktreeDir], process.cwd());
    } catch {
      rmSync(worktreeDir, { recursive: true, force: true });
    }
  }

  runCmd("git", ["worktree", "add", "--detach", worktreeDir, baseSha], process.cwd());

  const report = {
    schema_version: 1,
    base_sha: baseSha,
    generated_at: new Date().toISOString(),
    scopes: {}
  };

  const policyScopes = readValidationPolicy(process.cwd());
  try {
    report.scopes.go_core = measureGoCoverage(worktreeDir, reportsDir, policyScopes.goPackages);
    report.scopes.frontend_lib = measureFrontendCoverage(worktreeDir, policyScopes.frontendDir);
  } finally {
    try {
      runCmd("git", ["worktree", "remove", "--force", worktreeDir], process.cwd());
    } catch {
      rmSync(worktreeDir, { recursive: true, force: true });
    }
  }

  const reportPath = join(reportsDir, "baseline-report.json");
  writeFileSync(reportPath, JSON.stringify(report, null, 2) + "\n");
  console.log(reportPath);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
