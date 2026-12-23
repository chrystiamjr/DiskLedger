import { setTimeout as delay } from "node:timers/promises";
import { activeHumanDecision, isBareApproveCommand } from "./human-review-policy.mjs";

const COMMIT_CLOCK_SKEW_MS = 5_000;
const recordPrefix = (config, pull) => `diskledger-review-binding:${config.repository}:${pull.number}:`;

export async function readReviewBindings(api, config, pull) {
  const runs = await api.listCheckRuns(config.repository, pull.head.sha);
  const bindings = [];
  for (const run of runs) {
    if (
      run.app?.slug !== "github-actions" ||
      run.status !== "completed" ||
      run.conclusion !== "success" ||
      run.head_sha !== pull.head.sha
    ) {
      continue;
    }
    if (!run.external_id?.startsWith(recordPrefix(config, pull))) continue;
    let binding;
    try {
      binding = JSON.parse(run.output?.summary ?? "");
    } catch {
      continue;
    }
    if (!binding || typeof binding !== "object") continue;
    if (!Number.isSafeInteger(binding.comment_id) || binding.comment_id < 1 || binding.head_sha !== pull.head.sha) {
      continue;
    }
    if (
      run.external_id !== `${recordPrefix(config, pull)}${binding.comment_id}` ||
      run.name !== `human-review-record-${binding.comment_id}`
    ) {
      continue;
    }
    const recMs = Date.parse(binding.recorded_at);
    const createdMs = Date.parse(binding.comment_created_at);
    if (!Number.isFinite(recMs) || !Number.isFinite(createdMs) || recMs < createdMs) {
      continue;
    }
    bindings.push(binding);
  }
  return bindings;
}

export async function readHumanDecision(api, config, pull, comments) {
  const needsBindings = comments.some((c) => isBareApproveCommand(c?.body));
  const bindings = needsBindings ? await readReviewBindings(api, config, pull) : [];
  return activeHumanDecision(comments, pull.head.sha, config.humanReviewers, bindings);
}

export async function captureReviewBinding(api, config, pull, event) {
  const source = event?.comment;
  if (event?.action !== "created" || !event?.issue?.pull_request || !isBareApproveCommand(source?.body)) {
    return false;
  }
  if (!Number.isSafeInteger(source.id) || source.id < 1) {
    return false;
  }

  const comment = await api.getComment(config.repository, source.id);
  if (
    comment.id !== source.id ||
    comment.issue_url !== `https://api.github.com/repos/${config.repository}/issues/${pull.number}`
  ) {
    return false;
  }
  if (
    !isBareApproveCommand(comment.body) ||
    comment.body !== source.body ||
    comment.created_at !== source.created_at ||
    comment.updated_at !== source.updated_at
  ) {
    return false;
  }

  const authCheck = activeHumanDecision(
    [{ ...comment, body: `/reviewed ${pull.head.sha}` }],
    pull.head.sha,
    config.humanReviewers
  );
  if (authCheck.status !== "approved") {
    return false;
  }

  const existing = await readReviewBindings(api, config, pull);
  if (existing.some((b) => b.comment_id === comment.id)) {
    return true;
  }

  const fresh = await api.getPull(config.repository, pull.number);
  if (fresh.state !== "open" || fresh.merged || fresh.head?.sha !== pull.head.sha) {
    return false;
  }
  const allowedTargets = new Set(
    Array.isArray(config.targetBranches) && config.targetBranches.length > 0
      ? config.targetBranches
      : ["main"]
  );
  if (fresh.base?.repo?.full_name !== config.repository || !allowedTargets.has(fresh.base?.ref)) {
    return false;
  }

  const headCommit = await api.getCommit(config.repository, pull.head.sha);
  const committerDate = Date.parse(headCommit?.commit?.committer?.date ?? "");
  const commentCreated = Date.parse(comment.created_at);
  if (
    headCommit?.sha !== pull.head.sha ||
    !Number.isFinite(committerDate) ||
    !Number.isFinite(commentCreated) ||
    committerDate > commentCreated + COMMIT_CLOCK_SKEW_MS
  ) {
    return false;
  }

  const binding = {
    comment_id: comment.id,
    comment_created_at: comment.created_at,
    head_sha: pull.head.sha,
    recorded_at: new Date().toISOString()
  };

  await api.createCheckRun(config.repository, {
    name: `human-review-record-${comment.id}`,
    head_sha: pull.head.sha,
    external_id: `${recordPrefix(config, pull)}${comment.id}`,
    status: "completed",
    conclusion: "success",
    output: {
      title: `Human review recorded for ${pull.head.sha}`,
      summary: JSON.stringify(binding)
    }
  });

  for (const waitMs of [0, 250, 1000]) {
    if (waitMs) await delay(waitMs);
    const matches = (await readReviewBindings(api, config, pull)).filter(
      (b) => b.comment_id === comment.id
    );
    if (matches.length === 1) return true;
    if (matches.length > 1) break;
  }
  throw new Error("Automatic human review binding could not be verified");
}

export async function publishHumanReviewCheck(api, config, pull, decision) {
  const approved = decision.status === "approved";
  await api.createCheckRun(config.repository, {
    name: "human-review",
    head_sha: pull.head.sha,
    external_id: `diskledger-human-review:${config.repository}:${pull.number}:${pull.head.sha}`,
    status: "completed",
    conclusion: approved ? "success" : "action_required",
    output: {
      title: approved
        ? `Human review approved by @${decision.reviewer}`
        : `Human review ${decision.status} for ${pull.head.sha.slice(0, 7)}`,
      summary: approved
        ? `${decision.reason}\n\nBound SHA: \`${pull.head.sha}\``
        : `${decision.reason}\n\nMaintainer (${config.humanReviewers.map((u) => `@${u}`).join(", ")}) must comment \`/reviewed\` or \`/reviewed ${pull.head.sha}\` on PR #${pull.number}.`
    }
  });
}
