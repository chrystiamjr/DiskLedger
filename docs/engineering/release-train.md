# Control Room Release Train

DiskLedger uses a two-branch governance model (**`control-room` → `main`**) so individual features, fixes, and docs PRs are integrated and verified continuously without cutting noisy intermediate releases.

## Branch Flow

```mermaid
flowchart LR
  Dev["feat/* · fix/* · docs/* PR"] --> CR["control-room (Quality Checks + /reviewed)"]
  CR -- "Friday 16:00 BRT (cron) or manual Promote workflow" --> RelPR["release/control-room -> main PR (CHANGELOG.md + security audit + mandatory E2E + /reviewed)"]
  RelPR -- "Merge to main" --> Rel["Auto Tag vX.Y.Z + Universal macOS .zip + SHA256SUMS + GitHub Release + Homebrew Tap Cask"]
```

## 1. Day-to-Day Integration (`control-room`)

- Every development PR targets **`control-room`**.
- `Quality Checks` validates lint, tests, comparable coverage (≥ 80% Go and Frontend), and informational desktop E2E.
- Maintainer approves with `/reviewed` (`human-review`).
- Merging into `control-room` accumulates changes without creating tags or GitHub Releases.

## 2. Weekly & On-Demand Promotion (`Promote Control Room`)

- **Scheduled:** runs automatically every **Friday at 16:00 BRT (`0 19 * * 5` UTC)** via [`.github/workflows/promote-control-room.yml`](../../.github/workflows/promote-control-room.yml).
- **Auto-sync while open:** whenever a PR merges into `control-room`, if a promotion PR (`release/control-room` → `main`) is **already open**, the workflow automatically refreshes the branch, `CHANGELOG.md`, and PR summary (without opening a new PR mid-week or spamming priority ping comments).
- **Manual:** can be triggered anytime via **Actions → Promote Control Room → Run workflow** (with optional SemVer override: `auto`, `patch`, `minor`, `major`).
- If `origin/main..origin/control-room` has no new commits, the workflow exits cleanly without opening an empty PR.
- Otherwise, it:
  1. Computes the aggregate SemVer bump from Conventional Commits (`feat!:` / `BREAKING CHANGE:` → `major`, `feat:` → `minor`, other types → `patch`).
  2. Updates [`CHANGELOG.md`](../../CHANGELOG.md) on branch `release/control-room`.
  3. Opens (or updates) the promotion PR `release/control-room` → `main` with a **Control Room Audit Report** listing sensitive paths touched (`internal/policy/`, `internal/quarantine/`, `internal/scanner/`, `.github/`).
  4. Invokes `Quality Checks` via `workflow_call` in **promotion mode**, which additionally enforces:
     - `release-train-guard` (rejects any PR into `main` not coming from `control-room` / `release/control-room`)
     - `govulncheck ./...` Go vulnerability audit
     - **Mandatory `desktop-e2e`** (blocking on `main` promotions!)

## 3. Release Execution (`main` Merge)

- Once the maintainer verifies the promotion PR and comments `/reviewed`, merging into `main` automatically triggers [`.github/workflows/release.yml`](../../.github/workflows/release.yml):
  1. Detects the new top version in `CHANGELOG.md` (not yet tagged).
  2. Re-runs tests, builds the universal macOS `DiskLedger.app` (`darwin/universal`), and packages `DiskLedger-vX.Y.Z-macos-universal.zip` + `SHA256SUMS.txt`.
  3. Creates and pushes the annotated tag `vX.Y.Z` on `main`.
  4. Publishes the GitHub Release using the exact matching section from `CHANGELOG.md`.
  5. Fast-forwards `control-room` to `main` if no newer commits arrived on `control-room`.
  6. For stable SemVer releases (non-prerelease tags), runs `update-homebrew-tap` to render `Casks/diskledger.rb` via [`scripts/homebrew-cask.mjs`](../../scripts/homebrew-cask.mjs), verify Ruby syntax (`ruby -c`), and push the updated cask to [`chrystiamjr/homebrew-tap`](https://github.com/chrystiamjr/homebrew-tap).

### Required Release Secrets

- `HOMEBREW_TAP_TOKEN`: fine-grained GitHub Personal Access Token scoped to `chrystiamjr/homebrew-tap` with **Contents: Read and write** permission. `update-homebrew-tap` fails strictly if this secret is missing so no stable release drifts out of sync with the Homebrew Cask.
