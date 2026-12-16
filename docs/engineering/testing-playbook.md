# DiskLedger Testing & Validation Playbook

## Validation Policy Contract

All CI and local validation rules are declared in [`.github/validation-policy.json`](../../.github/validation-policy.json).

| Scope | Required Checks | Coverage Policy |
| --- | --- | --- |
| Go core (`./internal/...`) | `gofmt`, `go vet`, `golangci-lint`, `go test -race` | Floor **80.0%** statements; zero regression vs. PR base |
| Frontend (`frontend/`) | `eslint`, `svelte-check`, `vitest --coverage`, `vite build` | Floor **80.0%** statements (`src/lib/**`); zero regression vs. PR base |
| CI & process scripts (`scripts/`) | `node --test scripts/**/*.test.mjs` | Must pass on every change |
| Diff hygiene | `git diff --check`, offline secret pattern scan | Zero whitespace errors or token leaks |
| Desktop E2E (`desktop-e2e`) | Real Go E2E driver + Svelte UI screenshots + `wails build` | Informational during adoption (`DL-E2E-01`) |

## Local Validation

Enable repository Git hooks (`commit-msg` + `pre-commit`):

```bash
git config core.hooksPath .githooks
```

Run the full policy validator against `origin/main`:

```bash
node scripts/verify-validation.mjs --base origin/main --out /tmp/diskledger-validation
```

For quick local iteration with uncommitted changes, pass `--allow-dirty` (CI never permits a dirty tree).

## Comparable Coverage Baseline

CI binds every PR validation run to the tested merge commit via `scripts/ci-validation-revision.mjs`, extracts the immutable first parent (`CI_PR_BASE_SHA`), builds a clean temporary worktree via `scripts/prepare-validation-baseline.mjs`, and compares current coverage against that exact base. A missing coverage script on an older baseline is recorded explicitly as `comparable: false` rather than reported as `0%`.

## E2E Acceptance Contracts

Journeys live in [`docs/engineering/acceptance/journeys.json`](acceptance/journeys.json) and declare tier classification:

- **Tier 1 (`quarantine-lifecycle`):** data-integrity and safety-boundary journeys (`happy-path` scan → stage → restore byte-for-byte → purge + audit log; `bad-path` rejecting `Docker.raw`, `.git`, symlinks, and restore overwrite collisions).
- **Tier 2 (`scan-and-settings-flow`):** UX, progress hub, and settings workflows.

Contracts (`DL-E2E-01.json`) reference a journey ID and must never override its tier. Run locally:

```bash
node scripts/e2e/run.mjs --out /tmp/diskledger-e2e
```

Inspect the offline report at `/tmp/diskledger-e2e/evidence/index.html`.
