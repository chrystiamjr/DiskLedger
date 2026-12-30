#!/usr/bin/env node
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const STABLE_SEMVER_RE = /^v?(\d+\.\d+\.\d+)$/;
const SHA256_RE = /^[0-9a-f]{64}$/i;

export function parseStableVersion(raw) {
  const m = String(raw ?? "").trim().match(STABLE_SEMVER_RE);
  return m ? m[1] : null;
}

export function normalizeStableVersion(raw) {
  const version = parseStableVersion(raw);
  if (!version) {
    throw new Error(
      `Invalid stable SemVer version "${raw}". Expected X.Y.Z or vX.Y.Z without prerelease suffix.`
    );
  }
  return version;
}

export function validateSha256(raw) {
  const normalized = String(raw ?? "").trim().toLowerCase();
  if (!SHA256_RE.test(normalized)) {
    throw new Error(`Invalid SHA-256 hex digest "${raw}". Expected 64 hexadecimal characters.`);
  }
  return normalized;
}

export function archiveNameForVersion(rawVersion) {
  const version = normalizeStableVersion(rawVersion);
  return `DiskLedger-v${version}-macos-universal.zip`;
}

export function parseSha256Sums(checksumsText, targetArchive) {
  const target = String(targetArchive ?? "").trim();
  if (!target) {
    throw new Error("Target archive filename is required to parse SHA256SUMS.");
  }

  for (const rawLine of String(checksumsText ?? "").split(/\r?\n/)) {
    const line = rawLine.trim();
    if (!line) continue;
    const match = line.match(/^([0-9a-fA-F]{64})\s+\*?(.+)$/);
    if (!match) continue;
    const [, digest, filename] = match;
    if (filename.trim() === target) {
      return validateSha256(digest);
    }
  }

  throw new Error(`SHA-256 entry for "${target}" not found in checksums input.`);
}

export function renderDiskLedgerCask({ version, sha256 }) {
  const cleanVersion = normalizeStableVersion(version);
  const cleanSha256 = validateSha256(sha256);

  return [
    'cask "diskledger" do',
    `  version "${cleanVersion}"`,
    `  sha256 "${cleanSha256}"`,
    "",
    '  url "https://github.com/chrystiamjr/DiskLedger/releases/download/v#{version}/DiskLedger-v#{version}-macos-universal.zip"',
    '  name "DiskLedger"',
    '  desc "Safe storage diagnostics and two-stage reversible quarantine"',
    '  homepage "https://github.com/chrystiamjr/DiskLedger"',
    "",
    "  livecheck do",
    "    url :url",
    "    strategy :github_latest",
    "  end",
    "",
    "  depends_on :macos",
    "",
    '  app "DiskLedger.app"',
    "",
    "  zap trash: [",
    '    "~/.config/diskledger",',
    '    "~/Library/Caches/com.wails.DiskLedger",',
    '    "~/Library/Preferences/com.wails.DiskLedger.plist",',
    '    "~/Library/WebKit/com.wails.DiskLedger",',
    "  ]",
    "",
    "  caveats <<~EOS",
    "    DiskLedger is not notarized with an Apple Developer ID yet.",
    "    On first launch, clear the macOS quarantine attribute:",
    "      xattr -dr com.apple.quarantine /Applications/DiskLedger.app",
    "",
    "    Your reversible quarantine directory (~/.local/state/diskledger) is",
    "    intentionally preserved by `brew uninstall --zap` so staged files",
    "    are never deleted silently.",
    "  EOS",
    "end",
    ""
  ].join("\n");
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

function resolveSha256FromFlags(flags, version) {
  if (flags.sha256) {
    return validateSha256(flags.sha256);
  }
  if (flags.checksums) {
    const checksumsText = readFileSync(resolve(flags.checksums), "utf8");
    const archive = flags.archive || archiveNameForVersion(version);
    return parseSha256Sums(checksumsText, archive);
  }
  throw new Error("Provide either --sha256 <hex> or --checksums <SHA256SUMS.txt>.");
}

function main() {
  const [cmd, ...rest] = process.argv.slice(2);
  const flags = parseFlags(rest);

  if (cmd === "render") {
    const version = normalizeStableVersion(flags.version);
    const sha256 = resolveSha256FromFlags(flags, version);
    const cask = renderDiskLedgerCask({ version, sha256 });
    if (flags.out) {
      const outPath = resolve(flags.out);
      mkdirSync(dirname(outPath), { recursive: true });
      writeFileSync(outPath, cask, "utf8");
      console.log(`Wrote Homebrew Cask for DiskLedger v${version} to ${outPath}`);
    } else {
      process.stdout.write(cask);
    }
    return;
  }

  if (cmd === "sha256") {
    const version = normalizeStableVersion(flags.version);
    const sha256 = resolveSha256FromFlags(flags, version);
    process.stdout.write(`${sha256}\n`);
    return;
  }

  if (cmd === "check-stable") {
    const rawTag = String(flags.tag ?? "").trim();
    const version = parseStableVersion(rawTag);
    console.log(JSON.stringify({ stable: Boolean(version), version, tag: rawTag }));
    return;
  }

  console.error("Unknown command. Use: render | sha256 | check-stable");
  process.exit(2);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
