import test from "node:test";
import assert from "node:assert/strict";
import { parseGoCoverTotal } from "./prepare-validation-baseline.mjs";
import {
  evaluateCoverage,
  renderMarkdownSummary,
  scanDiffForSecrets
} from "./verify-validation.mjs";

test("parseGoCoverTotal extracts aggregate statement percentage", () => {
  const sample = [
    "github.com/envolvosystems/heap-sweeper/internal/policy/policy.go:42: Evaluate 100.0%",
    "total:\t\t\t\t\t(statements)\t\t\t81.7%"
  ].join("\n");
  assert.equal(parseGoCoverTotal(sample), 81.7);
  assert.equal(parseGoCoverTotal("no summary"), null);
});

test("evaluateCoverage enforces floor and non-regression against comparable baseline", () => {
  const belowFloor = evaluateCoverage({
    scopeName: "go_core",
    measuredPct: 79.4,
    floorPct: 80.0,
    allowRegression: false
  });
  assert.equal(belowFloor.status, "failed");
  assert.match(belowFloor.reason, /below floor/);

  const regressed = evaluateCoverage({
    scopeName: "go_core",
    measuredPct: 81.0,
    floorPct: 80.0,
    allowRegression: false,
    tolerance: 0.05,
    baseline: { comparable: true, statements_pct: 82.0 }
  });
  assert.equal(regressed.status, "failed");
  assert.match(regressed.reason, /regressed/);

  const withinTolerance = evaluateCoverage({
    scopeName: "go_core",
    measuredPct: 81.97,
    floorPct: 80.0,
    allowRegression: false,
    tolerance: 0.05,
    baseline: { comparable: true, statements_pct: 82.0 }
  });
  assert.equal(withinTolerance.status, "passed");

  const nonComparable = evaluateCoverage({
    scopeName: "frontend_lib",
    measuredPct: 94.6,
    floorPct: 80.0,
    allowRegression: false,
    baseline: { comparable: false, reason: "bootstrap" }
  });
  assert.equal(nonComparable.status, "passed");
  assert.equal(nonComparable.baseline_comparable, false);
});

test("scanDiffForSecrets detects tokens on added lines while ignoring policy/tests", () => {
  const diff = [
    "+++ b/internal/bridge/app.go",
    "+const bad = 'ghp_123456789012345678901234567890123456'",
    "+++ b/.github/validation-policy.json",
    "+  \"ghp_123456789012345678901234567890123456\""
  ].join("\n");
  const hits = scanDiffForSecrets(diff, ["ghp_[A-Za-z0-9]{36}"]);
  assert.equal(hits.length, 1);
  assert.equal(hits[0].file, "internal/bridge/app.go");
});

test("renderMarkdownSummary formats report metadata and check rows", () => {
  const md = renderMarkdownSummary({
    status: "passed",
    head_sha: "a".repeat(40),
    base_sha: "b".repeat(40),
    dirty: false,
    generated_at: "2026-12-16T15:00:00Z",
    checks: {
      go_vet: { status: "passed", duration_ms: 120, detail: "0 vet issues" }
    }
  });
  assert.match(md, /DiskLedger Validation Report/);
  assert.match(md, /`go_vet` \| `passed` \| 120 \| 0 vet issues/);
});
