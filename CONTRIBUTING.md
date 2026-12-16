# Contributing to DiskLedger

Contributions are welcome. DiskLedger manages real user disk data, so every change must preserve its safety boundaries and pass the repository validation contracts.

## Getting Started

1. Follow the setup instructions in [docs/development.md](docs/development.md).
2. Enable the repository Git hooks so commits and formatting are checked before pushing:
   ```bash
   git config core.hooksPath .githooks
   ```
3. Use [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `docs:`, `chore:`, `ci:`, `test:`, `refactor:`, `build:`, `perf:`).

## Safety & Testing Rules

1. **Preserve the policy boundary:** `internal/policy` is the single authority for path eligibility (`quarantine`, `guided`, `readonly`). Never bypass `policy.EvaluateForStage`, never follow symlinks during scanning or staging, and keep all guided commands strictly read-only.
2. **Isolate every filesystem test:** All Go and E2E tests must operate inside `t.TempDir()` or temporary directories — never read, move, or delete real user paths.
3. **Maintain coverage floors without regression:**
   - Go core (`./internal/...`): **≥ 80.0%** statements, no regression vs. `main`.
   - Frontend helpers (`frontend/src/lib/**`): **≥ 80.0%** statements, no regression vs. `main`.
4. **Keep UI changes sober and macOS-native:** Use the semantic tokens in `frontend/src/styles/tokens.css` so both light and dark modes stay crisp and consistent.

## Pre-PR Verification

Run the local validation policy before opening a pull request:

```bash
node scripts/verify-validation.mjs --base origin/main --out /tmp/diskledger-validation
```

If your changes touch `internal/`, `frontend/`, `main.go`, or E2E contracts, also run the acceptance suite:

```bash
node scripts/e2e/run.mjs --out /tmp/diskledger-e2e
```

## Pull Request & Review Process

- Every PR targeting `main` runs `Quality Checks` (`validation-gate` + informational `desktop-e2e` when monitored paths change).
- Merging requires both `validation-gate` and an explicit `human-review` decision recorded by an authorized maintainer (`/reviewed` or `/reviewed <head-sha>`). See [Human Review Delivery](docs/engineering/human-review-delivery.md) and [Testing Playbook](docs/engineering/testing-playbook.md).
