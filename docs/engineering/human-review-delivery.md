# Human Review Delivery Policy

DiskLedger enforces an explicit, tamper-evident human review gate alongside automated CI checks.

## Policy Contract

Maintainers authorized to record a human review decision are listed in [`.github/review-delivery.json`](../../.github/review-delivery.json).

## Trust Boundary

`.github/workflows/human-review.yml` always checks out the trusted default branch (`main`) and runs metadata-only checks over the GitHub API. It never executes PR-head code or installs dependencies from a pull request.

## Maintainer Commands

On an open pull request targeting `main`, an authorized maintainer records a decision via a single-line comment:

- `/reviewed` — approves the current PR head. Trusted automation verifies the live unedited comment and records an immutable check-run (`human-review-record-<comment-id>`) binding that comment ID to the exact `head.sha`.
- `/reviewed <full-40-char-head-sha>` — explicitly approves a specific commit SHA without needing an automatic binding check-run.
- `/revoke-review` or `/revoke-review <full-40-char-head-sha>` — revokes the active approval.

## Immutability Rules

- **Edited comments are ignored** (`updated_at !== created_at`).
- **New commits invalidate previous approvals** (a new `head.sha` requires a fresh `/reviewed` comment).
- **Delayed events after PR updates are refused** (`pull.updated_at > comment.created_at`).
- **Automation never posts `/reviewed` or `/revoke-review`** — only human maintainers issue those commands.

## Branch Protection (`main`)

Recommended required status checks on `main`:
1. `validation-gate` (from `Quality Checks`)
2. `human-review` (from `Human Review`)
