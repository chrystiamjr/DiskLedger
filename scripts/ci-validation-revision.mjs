#!/usr/bin/env node
import { appendFileSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const SHA_RE = /^[0-9a-f]{40}$/;

export function resolveValidationRevision({ headSha, parents, expectedPrHeadSha }) {
  if (!SHA_RE.test(headSha)) {
    throw new Error(`Invalid checkout HEAD SHA: ${headSha}`);
  }
  const cleanParents = parents.filter((p) => SHA_RE.test(p));

  if (expectedPrHeadSha) {
    if (!SHA_RE.test(expectedPrHeadSha)) {
      throw new Error(`Invalid CI_PR_HEAD_SHA: ${expectedPrHeadSha}`);
    }
    if (cleanParents.length >= 2) {
      if (cleanParents[1] !== expectedPrHeadSha) {
        throw new Error(
          `Tested merge commit second parent (${cleanParents[1]}) does not match PR head (${expectedPrHeadSha}).`
        );
      }
      return {
        testedSha: headSha,
        prHeadSha: expectedPrHeadSha,
        baseSha: cleanParents[0],
        isMergeCommit: true
      };
    }
    if (headSha !== expectedPrHeadSha) {
      throw new Error(`Checkout HEAD (${headSha}) does not match PR head (${expectedPrHeadSha}).`);
    }
    if (cleanParents.length < 1) {
      throw new Error("Cannot determine base SHA for root commit.");
    }
    return {
      testedSha: headSha,
      prHeadSha: expectedPrHeadSha,
      baseSha: cleanParents[0],
      isMergeCommit: false
    };
  }

  return {
    testedSha: headSha,
    prHeadSha: headSha,
    baseSha: cleanParents[0] ?? headSha,
    isMergeCommit: cleanParents.length >= 2
  };
}

function main() {
  const headSha = execFileSync("git", ["rev-parse", "HEAD"], { encoding: "utf8" }).trim();
  const revList = execFileSync("git", ["rev-list", "--parents", "-n", "1", "HEAD"], {
    encoding: "utf8"
  })
    .trim()
    .split(/\s+/);
  const parents = revList.slice(1);
  const resolved = resolveValidationRevision({
    headSha,
    parents,
    expectedPrHeadSha: process.env.CI_PR_HEAD_SHA?.trim() || ""
  });

  if (process.env.GITHUB_ENV) {
    appendFileSync(
      process.env.GITHUB_ENV,
      [
        `CI_TESTED_SHA=${resolved.testedSha}`,
        `CI_PR_HEAD_SHA=${resolved.prHeadSha}`,
        `CI_PR_BASE_SHA=${resolved.baseSha}`
      ].join("\n") + "\n"
    );
  }

  console.log(JSON.stringify(resolved, null, 2));
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
