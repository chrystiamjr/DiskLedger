#!/usr/bin/env node
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import {
  captureReviewBinding,
  publishHumanReviewCheck,
  readHumanDecision
} from "./human-review-binding.mjs";

function createGitHubApi(token) {
  async function request(path, method = "GET", body = undefined) {
    const res = await fetch(`https://api.github.com${path}`, {
      method,
      headers: {
        Accept: "application/vnd.github+json",
        Authorization: `Bearer ${token}`,
        "X-GitHub-Api-Version": "2022-11-28",
        ...(body ? { "Content-Type": "application/json" } : {})
      },
      body: body ? JSON.stringify(body) : undefined
    });
    if (!res.ok) {
      const txt = await res.text();
      throw new Error(`GitHub API ${method} ${path} failed (${res.status}): ${txt}`);
    }
    return res.json();
  }

  return {
    getPull: (repo, num) => request(`/repos/${repo}/pulls/${num}`),
    getCommit: (repo, sha) => request(`/repos/${repo}/commits/${sha}`),
    getComment: (repo, id) => request(`/repos/${repo}/issues/comments/${id}`),
    async listComments(repo, num) {
      const all = [];
      for (let page = 1; page <= 20; page++) {
        const chunk = await request(`/repos/${repo}/issues/${num}/comments?per_page=100&page=${page}`);
        all.push(...chunk);
        if (chunk.length < 100) break;
      }
      return all;
    },
    async listCheckRuns(repo, sha) {
      const all = [];
      for (let page = 1; page <= 10; page++) {
        const data = await request(`/repos/${repo}/commits/${sha}/check-runs?filter=all&per_page=100&page=${page}`);
        const runs = data.check_runs ?? [];
        all.push(...runs);
        if (runs.length < 100) break;
      }
      return all;
    },
    createCheckRun: (repo, payload) => request(`/repos/${repo}/check-runs`, "POST", payload)
  };
}

async function main() {
  const token = process.env.GH_TOKEN;
  const eventPath = process.env.GITHUB_EVENT_PATH;
  const eventName = process.env.GITHUB_EVENT_NAME;
  if (!token || !eventPath) {
    throw new Error("GH_TOKEN and GITHUB_EVENT_PATH are required.");
  }

  const config = JSON.parse(readFileSync(join(process.cwd(), ".github", "review-delivery.json"), "utf8"));
  const event = JSON.parse(readFileSync(eventPath, "utf8"));
  const api = createGitHubApi(token);

  let prNumber = null;
  if (eventName === "issue_comment" && event.issue?.pull_request) {
    prNumber = event.issue.number;
  } else if (eventName === "workflow_run") {
    prNumber = event.workflow_run?.pull_requests?.[0]?.number ?? null;
  }

  if (!prNumber) {
    console.log("No associated pull request found; skipping human-review synchronization.");
    return;
  }

  const allowedTargets = new Set(
    Array.isArray(config.targetBranches) && config.targetBranches.length > 0
      ? config.targetBranches
      : ["main"]
  );
  const pull = await api.getPull(config.repository, prNumber);
  if (
    pull.state !== "open" ||
    !allowedTargets.has(pull.base?.ref) ||
    pull.base?.repo?.full_name !== config.repository
  ) {
    console.log(
      `PR #${prNumber} is not an open PR targeting [${[...allowedTargets].join(", ")}] on ${config.repository}; skipping.`
    );
    return;
  }

  if (eventName === "issue_comment") {
    await captureReviewBinding(api, config, pull, event);
  }

  const comments = await api.listComments(config.repository, prNumber);
  const decision = await readHumanDecision(api, config, pull, comments);
  await publishHumanReviewCheck(api, config, pull, decision);
  console.log(JSON.stringify({ prNumber, headSha: pull.head.sha, decision }, null, 2));
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().catch((err) => {
    console.error(err);
    process.exit(1);
  });
}
