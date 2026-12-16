import test from "node:test";
import assert from "node:assert/strict";
import { acceptanceStatus, readContract, validateContract } from "./contract.mjs";
import { isPathApplicable, readPolicy } from "./policy.mjs";

const HEAD = "a".repeat(40);

test("readContract validates live DiskLedger journeys and DL-E2E-01 contract", () => {
  const { contract, tier } = readContract();
  assert.equal(contract.ticket, "DL-E2E-01");
  assert.equal(contract.journey, "quarantine-lifecycle");
  assert.equal(tier, 1);
});

test("validateContract rejects ticket-level tier overrides and missing artifacts", () => {
  const { contract, catalog } = readContract();
  assert.throws(
    () => validateContract({ ...contract, tier: 2 }, catalog),
    /must not override tier/
  );
  const broken = {
    ...contract,
    scenarios: contract.scenarios.map((s) =>
      s.id === "happy-path" ? { ...s, required_artifacts: ["report.json"] } : s
    )
  };
  assert.throws(() => validateContract(broken, catalog), /Incomplete or mismatched/);
});

test("isPathApplicable selects E2E only when monitored paths change", () => {
  const policy = readPolicy();
  assert.equal(isPathApplicable(["README.md", "ROADMAP.md"], policy.paths), false);
  assert.equal(isPathApplicable(["internal/quarantine/quarantine.go"], policy.paths), true);
  assert.equal(isPathApplicable(["frontend/src/components/AreaList.svelte"], policy.paths), true);
});

test("acceptanceStatus enforces commit binding, run metadata, and all required artifacts", () => {
  const resolved = readContract();
  const policy = readPolicy();
  const run = { id: "9001", run_attempt: "1" };
  const allPaths = [
    "index.html",
    "divergence.json",
    "contract.json",
    "journeys.json",
    ...policy.artifacts.map((a) => `scenarios/happy-path/${a}`),
    ...policy.artifacts.map((a) => `scenarios/bad-path/${a}`)
  ];
  const report = {
    schema_version: 1,
    ticket: "DL-E2E-01",
    journey: "quarantine-lifecycle",
    tier: 1,
    head_sha: HEAD,
    dirty: false,
    ci_run_id: "9001",
    ci_run_attempt: "1",
    status: "passed",
    cases: [
      { id: "happy-path", status: "passed", observed: "success" },
      { id: "bad-path", status: "passed", observed: "rejected_protected" }
    ]
  };

  assert.equal(acceptanceStatus(report, HEAD, run, allPaths, resolved), "passed");
  assert.equal(
    acceptanceStatus(report, "b".repeat(40), run, allPaths, resolved),
    "pending"
  );
  assert.equal(
    acceptanceStatus(
      report,
      HEAD,
      run,
      allPaths.filter((p) => p !== "scenarios/bad-path/audit.log"),
      resolved
    ),
    "pending"
  );
  assert.equal(
    acceptanceStatus(
      { ...report, cases: [{ id: "happy-path", status: "failed", observed: "error" }, report.cases[1]] },
      HEAD,
      run,
      allPaths,
      resolved
    ),
    "failed"
  );
});
