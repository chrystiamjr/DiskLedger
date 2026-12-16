import test from "node:test";
import assert from "node:assert/strict";
import { activeHumanDecision, parseReviewCommand } from "./human-review-policy.mjs";
import { captureReviewBinding, readHumanDecision } from "./human-review-binding.mjs";

const HEAD = "a".repeat(40);
const OLD = "b".repeat(40);
const REVIEWERS = ["chrystiamjr"];

function makeComment(overrides) {
  return {
    id: 101,
    body: "/reviewed",
    created_at: "2026-12-16T12:00:00Z",
    updated_at: "2026-12-16T12:00:00Z",
    user: { login: "chrystiamjr", type: "User" },
    ...overrides
  };
}

test("parseReviewCommand accepts only exact bare or SHA commands", () => {
  assert.deepEqual(parseReviewCommand("/reviewed"), { action: "approve", sha: null });
  assert.deepEqual(parseReviewCommand(`/reviewed ${HEAD}`), { action: "approve", sha: HEAD });
  assert.deepEqual(parseReviewCommand("/revoke-review"), { action: "revoke", sha: null });
  assert.deepEqual(parseReviewCommand(`/revoke-review ${HEAD}`), { action: "revoke", sha: HEAD });
  assert.equal(parseReviewCommand("/reviewed shortsha"), null);
  assert.equal(parseReviewCommand("/reviewed\nextra line"), null);
});

test("bare /reviewed stays pending without immutable binding and approves with exactly one binding", () => {
  const comments = [makeComment({ id: 55, body: "/reviewed" })];
  assert.equal(activeHumanDecision(comments, HEAD, REVIEWERS, []).status, "pending");

  const bound = activeHumanDecision(comments, HEAD, REVIEWERS, [
    { comment_id: 55, head_sha: HEAD }
  ]);
  assert.equal(bound.status, "approved");
  assert.equal(bound.mode, "bound_comment");
});

test("explicit SHA approves, edited comment and unauthorized author are ignored, and revoke overrides", () => {
  const edited = makeComment({
    id: 1,
    body: `/reviewed ${HEAD}`,
    updated_at: "2026-12-16T12:05:00Z"
  });
  const outsider = makeComment({
    id: 2,
    body: `/reviewed ${HEAD}`,
    user: { login: "random-user", type: "User" }
  });
  const oldSha = makeComment({ id: 3, body: `/reviewed ${OLD}` });
  assert.equal(activeHumanDecision([edited, outsider, oldSha], HEAD, REVIEWERS).status, "pending");

  const valid = makeComment({
    id: 4,
    body: `/reviewed ${HEAD}`,
    created_at: "2026-12-16T12:10:00Z",
    updated_at: "2026-12-16T12:10:00Z"
  });
  assert.equal(activeHumanDecision([valid], HEAD, REVIEWERS).status, "approved");

  const revoke = makeComment({
    id: 5,
    body: "/revoke-review",
    created_at: "2026-12-16T12:15:00Z",
    updated_at: "2026-12-16T12:15:00Z"
  });
  assert.equal(activeHumanDecision([valid, revoke], HEAD, REVIEWERS).status, "revoked");
});

test("captureReviewBinding binds fresh PR head on main or control-room and refuses delayed or unauthorized base", async () => {
  const config = {
    version: 1,
    repository: "chrystiamjr/DiskLedger",
    targetBranches: ["main", "control-room"],
    humanReviewers: REVIEWERS
  };
  const pull = {
    number: 2,
    state: "open",
    merged: false,
    updated_at: "2026-12-16T11:55:00Z",
    head: { sha: HEAD },
    base: { ref: "control-room", repo: { full_name: "chrystiamjr/DiskLedger" } }
  };
  const comment = makeComment({
    id: 77,
    issue_url: "https://api.github.com/repos/chrystiamjr/DiskLedger/issues/2"
  });

  const runs = [];
  const api = {
    getComment: async () => comment,
    getPull: async () => pull,
    listCheckRuns: async () => runs,
    createCheckRun: async (_repo, payload) => {
      runs.push({ ...payload, app: { slug: "github-actions" } });
      return payload;
    }
  };

  const event = { action: "created", issue: { pull_request: {} }, comment };
  const bound = await captureReviewBinding(api, config, pull, event);
  assert.equal(bound, true);
  assert.equal(runs.length, 1);

  const decision = await readHumanDecision(api, config, pull, [comment]);
  assert.equal(decision.status, "approved");

  // Delayed event where PR was updated AFTER comment was posted must be refused.
  const staleApi = {
    ...api,
    getPull: async () => ({ ...pull, updated_at: "2026-12-16T12:05:00Z" }),
    listCheckRuns: async () => []
  };
  const staleBound = await captureReviewBinding(staleApi, config, pull, event);
  assert.equal(staleBound, false);

  // Non-configured base branch must be refused.
  const otherBaseApi = {
    ...api,
    getPull: async () => ({ ...pull, base: { ...pull.base, ref: "random-branch" } }),
    listCheckRuns: async () => []
  };
  assert.equal(await captureReviewBinding(otherBaseApi, config, pull, event), false);
});
