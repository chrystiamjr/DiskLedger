import test from "node:test";
import assert from "node:assert/strict";
import { validateCommitMessage } from "./validate-commit-msg.mjs";

test("accepts standard conventional commit messages", () => {
  for (const msg of [
    "feat: add validation policy contract",
    "fix(ui): avoid backward ring animation",
    "ci(release): package universal macOS archive",
    "refactor(internal/scanner)!: simplify worker budget",
    "Merge pull request #1 from chrystiamjr/feat/go-wails-gui",
    'Revert "feat: experimental toggle"'
  ]) {
    const res = validateCommitMessage(msg);
    assert.equal(res.valid, true, `expected valid for "${msg}": ${res.reason}`);
  }
});

test("ignores git comment lines and rejects malformed subjects", () => {
  assert.equal(validateCommitMessage("# comment only\n").valid, false);
  assert.equal(validateCommitMessage("wip stuff").valid, false);
  assert.equal(validateCommitMessage("feat: a").valid, false);
  assert.equal(validateCommitMessage("unknown(ci): something valid").valid, false);
  assert.equal(validateCommitMessage("# Please enter commit\nfix(ci): handle merge parents\n").valid, true);
});
