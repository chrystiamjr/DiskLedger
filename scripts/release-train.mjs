#!/usr/bin/env node
import { execFileSync } from "node:child_process";
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

const SEMVER_RE = /^v?(\d+)\.(\d+)\.(\d+)$/;
const COMMIT_RE = /^([a-z]+)(?:\(([^)]+)\))?(!)?:\s+(.+)$/;

const SENSITIVE_PREFIXES = [
  "internal/policy/",
  "internal/quarantine/",
  "internal/scanner/",
  ".github/workflows/",
  ".github/validation-policy.json",
  ".github/review-delivery.json",
  ".github/desktop-e2e.json"
];

export function parseSemver(raw) {
  const m = String(raw ?? "").trim().match(SEMVER_RE);
  if (!m) return null;
  return {
    major: Number.parseInt(m[1], 10),
    minor: Number.parseInt(m[2], 10),
    patch: Number.parseInt(m[3], 10)
  };
}

export function bumpVersion(currentRaw, bump) {
  const cur = parseSemver(currentRaw) ?? { major: 0, minor: 0, patch: 0 };
  if (bump === "major") return `${cur.major + 1}.0.0`;
  if (bump === "minor") return `${cur.major}.${cur.minor + 1}.0`;
  if (bump === "patch") return `${cur.major}.${cur.minor}.${cur.patch + 1}`;
  return `${cur.major}.${cur.minor}.${cur.patch}`;
}

export function classifyCommit(subject, body = "") {
  const trimmed = String(subject ?? "").trim();
  const bodyStr = String(body ?? "");
  const m = trimmed.match(COMMIT_RE);
  if (!m) {
    return {
      type: "other",
      scope: "",
      breaking: /BREAKING CHANGE:/i.test(bodyStr),
      description: trimmed,
      bump: /BREAKING CHANGE:/i.test(bodyStr) ? "major" : "patch"
    };
  }
  const [, type, scope = "", bang, description] = m;
  const breaking = Boolean(bang) || /BREAKING CHANGE:/i.test(bodyStr);
  let bump = "patch";
  if (breaking) bump = "major";
  else if (type === "feat") bump = "minor";
  else if (["fix", "perf", "refactor", "docs", "ci", "chore", "build", "style", "test", "revert"].includes(type)) {
    bump = "patch";
  }
  return { type, scope, breaking, description, bump };
}

const BUMP_RANK = { none: 0, patch: 1, minor: 2, major: 3 };

function sectionForType(type, breaking) {
  if (breaking) return "Breaking Changes";
  if (type === "feat") return "Features";
  if (type === "fix" || type === "revert") return "Fixes";
  if (type === "perf" || type === "refactor") return "Performance & Refactor";
  if (type === "docs") return "Documentation";
  if (type === "ci" || type === "build" || type === "chore" || type === "test") return "CI & Tooling";
  return "Other";
}

export function detectSensitiveFiles(changedFiles) {
  return (Array.isArray(changedFiles) ? changedFiles : []).filter((file) =>
    SENSITIVE_PREFIXES.some((prefix) =>
      prefix.endsWith("/") ? file.startsWith(prefix) : file === prefix
    )
  );
}

export function analyzeBatch({
  baseTag = "v0.1.0",
  commits = [],
  changedFiles = [],
  overrideBump = "auto"
}) {
  const sections = {
    "Breaking Changes": [],
    Features: [],
    Fixes: [],
    "Performance & Refactor": [],
    Documentation: [],
    "CI & Tooling": [],
    Other: []
  };

  let computedBump = "none";
  const parsedCommits = [];

  for (const commit of commits) {
    const subject = String(commit.subject ?? "").trim();
    if (!subject || subject.startsWith("Merge ") || subject.startsWith("chore(release):")) {
      continue;
    }
    const cls = classifyCommit(subject, commit.body ?? "");
    if (BUMP_RANK[cls.bump] > BUMP_RANK[computedBump]) {
      computedBump = cls.bump;
    }
    const section = sectionForType(cls.type, cls.breaking);
    const shortSha = String(commit.sha ?? "").slice(0, 7);
    const entry = cls.scope
      ? `**${cls.scope}:** ${cls.description}${shortSha ? ` (\`${shortSha}\`)` : ""}`
      : `${cls.description}${shortSha ? ` (\`${shortSha}\`)` : ""}`;
    sections[section].push(entry);
    parsedCommits.push({ sha: commit.sha ?? "", subject, ...cls });
  }

  let effectiveBump = computedBump;
  if (["patch", "minor", "major"].includes(overrideBump) && parsedCommits.length > 0) {
    effectiveBump = overrideBump;
  }

  const nextVersion = effectiveBump === "none" ? null : bumpVersion(baseTag, effectiveBump);
  const sensitiveFiles = detectSensitiveFiles(changedFiles);

  return {
    base_tag: baseTag,
    computed_bump: computedBump,
    effective_bump: effectiveBump,
    next_version: nextVersion,
    next_tag: nextVersion ? `v${nextVersion}` : null,
    commit_count: parsedCommits.length,
    sensitive_files: sensitiveFiles,
    sections,
    commits: parsedCommits
  };
}

export function renderChangelogSection(version, dateIso, sections) {
  const lines = [`## [${version}] - ${dateIso}`, ""];
  for (const [heading, items] of Object.entries(sections)) {
    if (!Array.isArray(items) || items.length === 0) continue;
    lines.push(`### ${heading}`);
    for (const item of items) {
      lines.push(`- ${item}`);
    }
    lines.push("");
  }
  return lines.join("\n").trimEnd() + "\n";
}

function findChangelogSectionRange(lines, version) {
  const clean = String(version ?? "").replace(/^v/, "");
  const escaped = clean.replace(/\./g, "\\.");
  const startRe = new RegExp(`^## \\[${escaped}\\]`);
  let startIdx = -1;
  for (let i = 0; i < lines.length; i++) {
    if (startRe.test(lines[i])) {
      startIdx = i;
      break;
    }
  }
  if (startIdx === -1) return null;
  let endIdx = lines.length;
  for (let i = startIdx + 1; i < lines.length; i++) {
    if (/^## \[/.test(lines[i])) {
      endIdx = i;
      break;
    }
  }
  return { startIdx, endIdx };
}

export function prependChangelog(existingText, version, dateIso, sections) {
  const newBlock = renderChangelogSection(version, dateIso, sections);
  const text = String(existingText ?? "");
  const lines = text.split(/\r?\n/);

  // Replace existing section for same version idempotently if already present.
  const existingRange = findChangelogSectionRange(lines, version);
  if (existingRange) {
    const before = lines.slice(0, existingRange.startIdx).join("\n").trimEnd();
    const after = lines.slice(existingRange.endIdx).join("\n").replace(/^\n+/, "");
    const parts = [];
    if (before) parts.push(before);
    parts.push(newBlock.trimEnd());
    if (after) parts.push(after.trimEnd());
    return parts.join("\n\n") + "\n";
  }

  const headerMarker = /^## \[/m;
  const match = text.match(headerMarker);
  if (!match || match.index == null) {
    const base = text.trimEnd();
    return `${base ? `${base}\n\n` : "# Changelog\n\n"}${newBlock}`;
  }

  const before = text.slice(0, match.index).trimEnd();
  const after = text.slice(match.index);
  return `${before}\n\n${newBlock}\n${after}`;
}

export function readTopChangelogVersion(changelogText) {
  const m = String(changelogText ?? "").match(/^## \[(\d+\.\d+\.\d+)\]/m);
  return m ? m[1] : null;
}

export function extractChangelogSection(changelogText, version) {
  const lines = String(changelogText ?? "").split(/\r?\n/);
  const range = findChangelogSectionRange(lines, version);
  if (!range) return "";
  return lines.slice(range.startIdx, range.endIdx).join("\n").trim() + "\n";
}

export function renderPromotionPrBody(plan) {
  const lines = [
    `## Control Room Promotion — \`${plan.next_tag}\``,
    "",
    `- **Base tag:** \`${plan.base_tag}\``,
    `- **Calculated bump:** \`${plan.effective_bump}\` (\`${plan.commit_count}\` commit(s) accumulated in \`control-room\`)`,
    `- **Target release:** \`${plan.next_tag}\` (tag + universal macOS Release triggered automatically upon merge to \`main\`)`,
    ""
  ];

  if (plan.sensitive_files.length > 0) {
    lines.push("### Security & Safety Audit Scope");
    lines.push("");
    lines.push("Sensitive paths modified in this batch (verify safety invariants before `/reviewed`):");
    for (const file of plan.sensitive_files) {
      lines.push(`- \`${file}\``);
    }
    lines.push("");
  }

  lines.push("### Consolidated Changes");
  lines.push("");
  for (const [heading, items] of Object.entries(plan.sections)) {
    if (!items.length) continue;
    lines.push(`#### ${heading}`);
    for (const item of items) {
      lines.push(`- ${item}`);
    }
    lines.push("");
  }

  lines.push("### Release Gate Checklist");
  lines.push("- [ ] `Quality Checks` (`Core Validation`, mandatory `Desktop E2E Acceptance`, `release-train-guard`, `validation-gate`) passed");
  lines.push("- [ ] `CHANGELOG.md` reviewed for accuracy");
  lines.push("- [ ] Maintainer commented `/reviewed` on the final commit");
  lines.push("");
  return lines.join("\n");
}

function git(args) {
  return execFileSync("git", args, { encoding: "utf8" }).trim();
}

function getLatestSemverTag() {
  const raw = git(["tag", "--list", "v*", "--sort=-v:refname"]);
  for (const line of raw.split(/\r?\n/)) {
    const t = line.trim();
    if (SEMVER_RE.test(t)) return t;
  }
  return "v0.0.0";
}

function getCommitsBetween(baseRef, headRef) {
  const sep = "\x1e";
  const fieldSep = "\x1f";
  const raw = git([
    "log",
    "--no-merges",
    `--format=%H${fieldSep}%s${fieldSep}%b${sep}`,
    `${baseRef}..${headRef}`
  ]);
  if (!raw) return [];
  return raw
    .split(sep)
    .map((chunk) => chunk.trim())
    .filter(Boolean)
    .map((chunk) => {
      const [sha = "", subject = "", body = ""] = chunk.split(fieldSep);
      return { sha: sha.trim(), subject: subject.trim(), body: body.trim() };
    });
}

function getChangedFilesBetween(baseRef, headRef) {
  const raw = git(["diff", "--name-only", `${baseRef}..${headRef}`]);
  return raw
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean);
}

function parseFlags(argv) {
  const flags = {};
  for (let i = 0; i < argv.length; i++) {
    if (argv[i].startsWith("--")) {
      const key = argv[i].slice(2);
      const val = argv[i + 1] && !argv[i + 1].startsWith("--") ? argv[++i] : "true";
      flags[key] = val;
    }
  }
  return flags;
}

function main() {
  const [cmd, ...rest] = process.argv.slice(2);
  const flags = parseFlags(rest);

  if (cmd === "plan") {
    const baseRef = flags.base || "origin/main";
    const headRef = flags.head || "HEAD";
    const baseTag = flags["base-tag"] || getLatestSemverTag();
    const overrideBump = flags.override || "auto";
    const commits = getCommitsBetween(baseRef, headRef);
    const changedFiles = getChangedFilesBetween(baseRef, headRef);
    const plan = analyzeBatch({ baseTag, commits, changedFiles, overrideBump });
    if (flags.out) {
      writeFileSync(resolve(flags.out), JSON.stringify(plan, null, 2) + "\n");
    }
    if (flags["pr-body-out"] && plan.next_tag) {
      writeFileSync(resolve(flags["pr-body-out"]), renderPromotionPrBody(plan));
    }
    console.log(JSON.stringify(plan, null, 2));
    return;
  }

  if (cmd === "update-changelog") {
    const plan = JSON.parse(readFileSync(resolve(flags.plan), "utf8"));
    if (!plan.next_version) {
      throw new Error("Plan has no releasable version to write to CHANGELOG.md.");
    }
    const changelogPath = resolve(flags.changelog || "CHANGELOG.md");
    const existing = existsSync(changelogPath) ? readFileSync(changelogPath, "utf8") : "";
    const dateIso = flags.date || new Date().toISOString().slice(0, 10);
    const updated = prependChangelog(existing, plan.next_version, dateIso, plan.sections);
    writeFileSync(changelogPath, updated);
    console.log(`Updated ${changelogPath} with [${plan.next_version}] - ${dateIso}`);
    return;
  }

  if (cmd === "release-notes") {
    const changelogPath = resolve(flags.changelog || "CHANGELOG.md");
    const existing = existsSync(changelogPath) ? readFileSync(changelogPath, "utf8") : "";
    const section = extractChangelogSection(existing, flags.version);
    if (flags.out) {
      writeFileSync(resolve(flags.out), section);
    }
    process.stdout.write(section);
    return;
  }

  if (cmd === "check-main-release") {
    const changelogPath = resolve(flags.changelog || "CHANGELOG.md");
    const existing = existsSync(changelogPath) ? readFileSync(changelogPath, "utf8") : "";
    const topVersion = readTopChangelogVersion(existing);
    if (!topVersion) {
      console.log(JSON.stringify({ shouldRelease: false, reason: "no version heading in CHANGELOG.md" }));
      return;
    }
    const tag = `v${topVersion}`;
    const existingTags = new Set(
      git(["tag", "--list", "v*"])
        .split(/\r?\n/)
        .map((t) => t.trim())
        .filter(Boolean)
    );
    if (existingTags.has(tag)) {
      console.log(JSON.stringify({ shouldRelease: false, tag, version: topVersion, reason: `tag ${tag} already exists` }));
      return;
    }
    console.log(JSON.stringify({ shouldRelease: true, tag, version: topVersion, reason: `new changelog version ${tag}` }));
    return;
  }

  console.error("Unknown command. Use: plan | update-changelog | release-notes | check-main-release");
  process.exit(2);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
