#!/usr/bin/env node
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

export function readPolicy() {
  return JSON.parse(
    readFileSync(new URL("../../.github/desktop-e2e.json", import.meta.url), "utf8")
  );
}

export function isPathApplicable(changedFiles, policyPaths) {
  for (const file of changedFiles) {
    for (const pattern of policyPaths) {
      if (pattern.endsWith("/")) {
        if (file.startsWith(pattern)) return true;
      } else if (file === pattern) {
        return true;
      }
    }
  }
  return false;
}

function main() {
  const policy = readPolicy();
  const baseSha = process.env.PR_BASE_SHA?.trim();
  let applicable = true;
  if (baseSha) {
    const out = execFileSync("git", ["diff", "--name-only", `${baseSha}...HEAD`], {
      encoding: "utf8"
    });
    const changed = out
      .split(/\r?\n/)
      .map((s) => s.trim())
      .filter(Boolean);
    applicable = isPathApplicable(changed, policy.paths);
  }
  console.log(`applicable=${applicable ? "true" : "false"}`);
  console.log(`ticket=${policy.ticket}`);
  console.log(`scenario=${policy.scenario}`);
  console.log(`mode=${policy.mode}`);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
