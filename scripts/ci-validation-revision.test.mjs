import test from "node:test";
import assert from "node:assert/strict";
import { resolveValidationRevision } from "./ci-validation-revision.mjs";

const A = "a".repeat(40);
const B = "b".repeat(40);
const C = "c".repeat(40);
const D = "d".repeat(40);

test("derives baseSha from merge commit first parent and verifies second parent matches PR head", () => {
  const res = resolveValidationRevision({
    headSha: C,
    parents: [A, B],
    expectedPrHeadSha: B
  });
  assert.deepEqual(res, {
    testedSha: C,
    prHeadSha: B,
    baseSha: A,
    isMergeCommit: true
  });
});

test("rejects contradictory merge commit second parent", () => {
  assert.throws(
    () =>
      resolveValidationRevision({
        headSha: C,
        parents: [A, D],
        expectedPrHeadSha: B
      }),
    /does not match PR head/
  );
});

test("accepts direct non-merge PR head checkout when SHA matches", () => {
  const res = resolveValidationRevision({
    headSha: B,
    parents: [A],
    expectedPrHeadSha: B
  });
  assert.equal(res.baseSha, A);
  assert.equal(res.isMergeCommit, false);
});
