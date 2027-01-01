import test from "node:test";
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import {
  archiveNameForVersion,
  normalizeStableVersion,
  parseSha256Sums,
  parseStableVersion,
  renderDiskLedgerCask,
  validateSha256
} from "./homebrew-cask.mjs";

const SAMPLE_SHA = "299d8b2f90dc98f7f1bfc360f6dd2cfe0412ae6cdb3df1fde96441d39cfd6d53";
const SCRIPT_PATH = resolve("scripts/homebrew-cask.mjs");

test("parseStableVersion and normalizeStableVersion accept stable SemVer and reject prereleases", () => {
  assert.equal(parseStableVersion("0.3.0"), "0.3.0");
  assert.equal(parseStableVersion("v0.3.0"), "0.3.0");
  assert.equal(parseStableVersion("  v1.12.4  "), "1.12.4");
  assert.equal(parseStableVersion("v0.4.0-rc.1"), null);
  assert.equal(parseStableVersion("0.4.0-beta.2"), null);
  assert.equal(parseStableVersion("latest"), null);
  assert.equal(parseStableVersion("0.3"), null);

  assert.equal(normalizeStableVersion("v0.3.0"), "0.3.0");
  assert.throws(() => normalizeStableVersion("v0.4.0-rc.1"), /Invalid stable SemVer/);
  assert.throws(() => normalizeStableVersion(""), /Invalid stable SemVer/);
});

test("validateSha256 normalizes case and rejects invalid digests", () => {
  assert.equal(validateSha256(SAMPLE_SHA.toUpperCase()), SAMPLE_SHA);
  assert.throws(() => validateSha256("abc123"), /Invalid SHA-256/);
  assert.throws(() => validateSha256(`${"z".repeat(64)}`), /Invalid SHA-256/);
});

test("parseSha256Sums extracts matching archive digest in standard and binary formats", () => {
  const standard = [
    "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  other.zip",
    `${SAMPLE_SHA.toUpperCase()}  DiskLedger-v0.3.0-macos-universal.zip`
  ].join("\n");
  assert.equal(
    parseSha256Sums(standard, archiveNameForVersion("v0.3.0")),
    SAMPLE_SHA
  );

  const binaryFormat = `${SAMPLE_SHA} *DiskLedger-v0.3.0-macos-universal.zip\n`;
  assert.equal(
    parseSha256Sums(binaryFormat, "DiskLedger-v0.3.0-macos-universal.zip"),
    SAMPLE_SHA
  );

  assert.throws(
    () => parseSha256Sums(standard, "DiskLedger-v9.9.9-macos-universal.zip"),
    /not found/
  );
  assert.throws(() => parseSha256Sums(standard, ""), /Target archive filename is required/);
});

test("renderDiskLedgerCask outputs canonical Homebrew Cask preserving quarantine state", () => {
  const cask = renderDiskLedgerCask({ version: "v0.3.0", sha256: SAMPLE_SHA.toUpperCase() });

  assert.match(cask, /^cask "diskledger" do\n/);
  assert.match(cask, /version "0\.3\.0"/);
  assert.match(cask, new RegExp(`sha256 "${SAMPLE_SHA}"`));
  assert.match(
    cask,
    /url "https:\/\/github\.com\/chrystiamjr\/DiskLedger\/releases\/download\/v#\{version\}\/DiskLedger-v#\{version\}-macos-universal\.zip"/
  );
  assert.match(cask, /app "DiskLedger\.app"/);
  assert.match(cask, /"~\/\.config\/diskledger"/);
  assert.match(cask, /xattr -dr com\.apple\.quarantine \/Applications\/DiskLedger\.app/);
  assert.doesNotMatch(cask, /"~\/\.local\/state\/diskledger"/);
  assert.match(cask, /~\/\.local\/state\/diskledger/);
  assert.equal(cask, renderDiskLedgerCask({ version: "0.3.0", sha256: SAMPLE_SHA }));

  const rubyCheck = spawnSync("ruby", ["-c", "-"], { input: cask, encoding: "utf8" });
  if (!rubyCheck.error) {
    assert.equal(rubyCheck.status, 0, `ruby -c failed: ${rubyCheck.stderr}`);
  }
});

test("CLI render, sha256, and check-stable commands work end-to-end", () => {
  const dir = mkdtempSync(join(tmpdir(), "diskledger-cask-test-"));
  try {
    const checksumsFile = join(dir, "SHA256SUMS.txt");
    const outFile = join(dir, "Casks", "diskledger.rb");
    writeFileSync(
      checksumsFile,
      `${SAMPLE_SHA}  DiskLedger-v0.3.0-macos-universal.zip\n`,
      "utf8"
    );

    const extractedSha = execFileSync(
      process.execPath,
      [SCRIPT_PATH, "sha256", "--version", "v0.3.0", "--checksums", checksumsFile],
      { encoding: "utf8" }
    ).trim();
    assert.equal(extractedSha, SAMPLE_SHA);

    execFileSync(
      process.execPath,
      [
        SCRIPT_PATH,
        "render",
        "--version",
        "0.3.0",
        "--checksums",
        checksumsFile,
        "--out",
        outFile
      ],
      { encoding: "utf8" }
    );
    const written = readFileSync(outFile, "utf8");
    assert.equal(written, renderDiskLedgerCask({ version: "0.3.0", sha256: SAMPLE_SHA }));

    const stableJson = JSON.parse(
      execFileSync(process.execPath, [SCRIPT_PATH, "check-stable", "--tag", "v0.3.0"], {
        encoding: "utf8"
      })
    );
    assert.deepEqual(stableJson, { stable: true, version: "0.3.0", tag: "v0.3.0" });

    const preJson = JSON.parse(
      execFileSync(process.execPath, [SCRIPT_PATH, "check-stable", "--tag", "v0.4.0-rc.1"], {
        encoding: "utf8"
      })
    );
    assert.deepEqual(preJson, { stable: false, version: null, tag: "v0.4.0-rc.1" });

    const badCmd = spawnSync(process.execPath, [SCRIPT_PATH, "unknown"], { encoding: "utf8" });
    assert.equal(badCmd.status, 2);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});
