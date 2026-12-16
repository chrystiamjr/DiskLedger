#!/usr/bin/env node
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

const CONVENTIONAL_RE =
  /^(feat|fix|docs|chore|ci|test|refactor|build|perf|style|revert)(\([a-z0-9._/-]+\))?!?: .{3,120}$/;

const ALLOWED_SPECIAL_RE = /^(Merge (pull request|branch|remote-tracking branch)|Revert ")/;

export function validateCommitMessage(rawMessage) {
  const cleaned = String(rawMessage ?? "")
    .split(/\r?\n/)
    .filter((line) => !line.startsWith("#"))
    .join("\n")
    .trim();

  if (!cleaned) {
    return { valid: false, reason: "Commit message is empty." };
  }

  const subject = cleaned.split(/\r?\n/)[0].trim();
  if (ALLOWED_SPECIAL_RE.test(subject)) {
    return { valid: true, subject };
  }

  if (!CONVENTIONAL_RE.test(subject)) {
    return {
      valid: false,
      subject,
      reason:
        "Subject must follow Conventional Commits: <type>(<optional-scope>): <description> (e.g., feat(ci): add validation policy)."
    };
  }

  return { valid: true, subject };
}

function main() {
  const msgPath = process.argv[2];
  if (!msgPath) {
    console.error("Usage: node scripts/validate-commit-msg.mjs <commit-msg-file>");
    process.exit(2);
  }
  const content = readFileSync(msgPath, "utf8");
  const result = validateCommitMessage(content);
  if (!result.valid) {
    console.error(`Invalid commit message: ${result.reason}`);
    if (result.subject) {
      console.error(`  Got: ${result.subject}`);
    }
    process.exit(1);
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
