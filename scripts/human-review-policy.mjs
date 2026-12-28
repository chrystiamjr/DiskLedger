const SHA_RE = /^[0-9a-f]{40}$/;

export function parseReviewCommand(rawBody) {
  const normalized = String(rawBody ?? "").replace(/\r\n/g, "\n");
  const firstLine = normalized.split("\n")[0].trim();
  if (!firstLine) {
    return null;
  }
  if (firstLine === "/reviewed") {
    return { action: "approve", sha: null };
  }
  if (firstLine === "/revoke-review") {
    return { action: "revoke", sha: null };
  }
  const parts = firstLine.split(/\s+/);
  if (parts.length === 2 && SHA_RE.test(parts[1])) {
    if (parts[0] === "/reviewed") {
      return { action: "approve", sha: parts[1] };
    }
    if (parts[0] === "/revoke-review") {
      return { action: "revoke", sha: parts[1] };
    }
  }
  return null;
}

export function isBareApproveCommand(rawBody) {
  const cmd = parseReviewCommand(rawBody);
  return cmd?.action === "approve" && cmd.sha === null;
}

export function activeHumanDecision(comments, headSha, humanReviewers, bindings = []) {
  if (!SHA_RE.test(String(headSha ?? ""))) {
    return { status: "pending", reason: "invalid head SHA", head_sha: headSha ?? "" };
  }

  const allowed = new Set(
    (Array.isArray(humanReviewers) ? humanReviewers : []).map((u) => String(u).toLowerCase())
  );

  const bindingCountByComment = new Map();
  for (const b of Array.isArray(bindings) ? bindings : []) {
    if (b && b.head_sha === headSha && Number.isSafeInteger(b.comment_id)) {
      bindingCountByComment.set(b.comment_id, (bindingCountByComment.get(b.comment_id) ?? 0) + 1);
    }
  }

  const ordered = [...(Array.isArray(comments) ? comments : [])].sort((a, b) => {
    const tDiff = Date.parse(a?.created_at ?? "") - Date.parse(b?.created_at ?? "");
    if (Number.isFinite(tDiff) && tDiff !== 0) return tDiff;
    return (a?.id ?? 0) - (b?.id ?? 0);
  });

  let decision = {
    status: "pending",
    head_sha: headSha,
    reason: "Awaiting maintainer /reviewed comment for current PR head."
  };

  for (const comment of ordered) {
    if (!comment || typeof comment !== "object") continue;
    const login = String(comment.user?.login ?? "").toLowerCase();
    const userType = comment.user?.type ?? "User";
    if (!allowed.has(login) || userType !== "User") continue;

    // Edited comments are rejected to keep human decisions tamper-evident.
    if (!comment.created_at || comment.updated_at !== comment.created_at) continue;

    const cmd = parseReviewCommand(comment.body);
    if (!cmd) continue;

    if (cmd.action === "approve") {
      if (cmd.sha === headSha) {
        decision = {
          status: "approved",
          head_sha: headSha,
          reviewer: comment.user.login,
          comment_id: comment.id,
          decided_at: comment.created_at,
          mode: "explicit_sha",
          reason: `Approved by @${comment.user.login} via explicit SHA comment.`
        };
      } else if (cmd.sha === null) {
        const matches = bindingCountByComment.get(comment.id) ?? 0;
        if (matches === 1) {
          decision = {
            status: "approved",
            head_sha: headSha,
            reviewer: comment.user.login,
            comment_id: comment.id,
            decided_at: comment.created_at,
            mode: "bound_comment",
            reason: `Approved by @${comment.user.login} via immutably bound /reviewed comment #${comment.id}.`
          };
        }
      }
    } else if (cmd.action === "revoke") {
      if (cmd.sha === null || cmd.sha === headSha) {
        decision = {
          status: "revoked",
          head_sha: headSha,
          reviewer: comment.user.login,
          comment_id: comment.id,
          decided_at: comment.created_at,
          reason: `Review revoked by @${comment.user.login} at comment #${comment.id}.`
        };
      }
    }
  }

  return decision;
}
