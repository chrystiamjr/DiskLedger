import test from "node:test";
import assert from "node:assert/strict";
import {
  analyzeBatch,
  bumpVersion,
  classifyCommit,
  extractChangelogSection,
  prependChangelog,
  readTopChangelogVersion,
  renderPromotionPrBody
} from "./release-train.mjs";

test("bumpVersion increments major, minor, and patch cleanly", () => {
  assert.equal(bumpVersion("v0.1.0", "patch"), "0.1.1");
  assert.equal(bumpVersion("v0.1.0", "minor"), "0.2.0");
  assert.equal(bumpVersion("v0.1.0", "major"), "1.0.0");
  assert.equal(bumpVersion("0.1.0", "none"), "0.1.0");
});

test("classifyCommit handles conventional types and breaking changes", () => {
  assert.equal(classifyCommit("feat(ui): add dark theme").bump, "minor");
  assert.equal(classifyCommit("fix(scanner): prevent nil pointer").bump, "patch");
  assert.equal(classifyCommit("feat(policy)!: tighten blocklist").bump, "major");
  assert.equal(
    classifyCommit("refactor: change format", "BREAKING CHANGE: new schema").bump,
    "major"
  );
});

test("analyzeBatch computes aggregate SemVer and detects sensitive files", () => {
  const plan = analyzeBatch({
    baseTag: "v0.1.0",
    commits: [
      { sha: "1111111", subject: "fix(ui): align badge" },
      { sha: "2222222", subject: "feat(scanner): support custom depth" },
      { sha: "3333333", subject: "Merge pull request #12 from chrystiamjr/fix/x" }
    ],
    changedFiles: ["frontend/src/App.svelte", "internal/policy/policy.go"]
  });

  assert.equal(plan.effective_bump, "minor");
  assert.equal(plan.next_version, "0.2.0");
  assert.equal(plan.next_tag, "v0.2.0");
  assert.equal(plan.commit_count, 2);
  assert.deepEqual(plan.sensitive_files, ["internal/policy/policy.go"]);
  assert.equal(plan.sections.Features.length, 1);
  assert.equal(plan.sections.Fixes.length, 1);

  const prBody = renderPromotionPrBody(plan);
  assert.match(prBody, /Control Room Promotion — `v0\.2\.0`/);
  assert.match(prBody, /internal\/policy\/policy\.go/);
});

test("prependChangelog, readTopChangelogVersion, and extractChangelogSection round-trip idempotently", () => {
  const initial = "# Changelog\n\n## [0.1.0] - 2026-12-16\n\n### Features\n- Initial release\n";
  const updated = prependChangelog(initial, "0.2.0", "2026-12-20", {
    Features: ["Add control room flow (`abc1234`)"],
    Fixes: ["Fix badge alignment (`def5678`)"]
  });

  assert.equal(readTopChangelogVersion(updated), "0.2.0");
  const sec = extractChangelogSection(updated, "v0.2.0");
  assert.match(sec, /## \[0\.2\.0\] - 2026-12-20/);
  assert.match(sec, /Add control room flow/);
  assert.doesNotMatch(sec, /Initial release/);

  // Re-applying same version must replace, not duplicate.
  const reapplied = prependChangelog(updated, "0.2.0", "2026-12-21", {
    Features: ["Updated feature (`abc1234`)"]
  });
  assert.equal((reapplied.match(/## \[0\.2\.0\]/g) ?? []).length, 1);
  assert.match(reapplied, /Updated feature/);

  // Replacing the only/last section containing literal 'Z' characters must not corrupt or duplicate.
  const singleSection =
    "# Changelog\n\n## [0.1.0] - 2026-12-16\n\n### Features\n- Zero-downtime ZFS check\n- Extra bullet after Z\n";
  const replacedLast = prependChangelog(singleSection, "0.1.0", "2026-12-17", {
    Features: ["Clean replacement"]
  });
  assert.equal((replacedLast.match(/## \[0\.1\.0\]/g) ?? []).length, 1);
  assert.match(replacedLast, /Clean replacement/);
  assert.doesNotMatch(replacedLast, /Extra bullet after Z/);
  assert.doesNotMatch(replacedLast, /ZFS check/);
});
