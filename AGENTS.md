# DiskLedger Agent Guidelines

DiskLedger is a macOS desktop storage diagnostics utility built with **Go + Wails v2** (`internal/`, `main.go`) and **Svelte 5 + TypeScript + Vite** (`frontend/`). It operates on real user disk data, so safety boundaries and repository validation contracts are mandatory on every change.

## Branching & Pull Requests

- Every development PR targets **`control-room`** (never `main` directly; CI `release-train-guard` blocks non-promotion PRs to `main`). See `docs/engineering/release-train.md`.
- Enable repository hooks once per clone: `git config core.hooksPath .githooks`.
- Use Conventional Commits (`feat:`, `fix:`, `docs:`, `chore:`, `ci:`, `test:`, `refactor:`, `build:`, `perf:`).
- Merging requires `validation-gate` and an explicit `/reviewed` approval (`human-review`).

## Mandatory Pre-Push Validation Contracts

Do not substitute ad-hoc test commands for the repository validation orchestrator. Run the official policy runner before pushing:

```bash
node scripts/verify-validation.mjs --base origin/control-room --strict-tools --out /tmp/diskledger-validation
```

- Pass `--allow-dirty` only during local iteration before committing; CI rejects dirty trees.
- `--strict-tools` requires `golangci-lint` v2 compiled with the matching Go toolchain (`go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest`, with `$(go env GOPATH)/bin` in `PATH`).
- When touching `internal/`, `frontend/`, `main.go`, or E2E contracts, also run the desktop acceptance suite:

```bash
node scripts/e2e/run.mjs --out /tmp/diskledger-e2e
```

### Coverage & Policy Rules (`.github/validation-policy.json`)

- **Go core (`./internal/...`):** >= **80.0%** statements, zero regression vs. PR base.
- **Frontend helpers (`frontend/src/lib/**`):** >= **80.0%** statements, zero regression vs. PR base.
- **Translation parity:** keep `frontend/src/lib/i18n/en-US.ts`, `pt-BR.ts`, and Go `HintKey` values strictly in sync (`node scripts/check-translations.mjs`).
- **Build artifacts:** do not commit Vite output into `frontend/dist/`; restore the tracked `frontend/dist/index.html` placeholder if modified by a local `vite build`.

## Safety & Architecture Invariants

- **Single safety authority:** `internal/policy` decides `quarantine`, `guided`, or `readonly`. The frontend only renders backend decisions and never overrides eligibility.
- **Read-only by default:** startup performs zero filesystem scans and zero mutations. Guided commands must stay strictly read-only.
- **Fail-closed containment:** never follow symlinks (`FSOPT_NOFOLLOW` / `O_NOFOLLOW`), never cross mount points (`ATTR_DIR_MOUNTSTATUS` / device ID checks), and never bypass `policy.EvaluateForStage` or quarantine containment checks.
- **macOS syscalls & portability:** call Apple `libSystem` wrappers under `//go:build darwin && cgo` instead of deprecated direct `SYS_*` traps (`staticcheck SA1019`), and preserve a portable fallback under `//go:build !darwin || !cgo`.
- **Isolated tests:** every Go and E2E filesystem test must run inside `t.TempDir()` or temporary directories — never read, stage, or delete real user paths.

## Canonical References

- `ARCHITECTURE.md` — module layout and data flow
- `CONTRIBUTING.md` — contribution and safety rules
- `docs/features-and-safety.md` — two-stage quarantine and APFS caveats
- `docs/engineering/testing-playbook.md` — validation policy and E2E contracts
- `docs/engineering/release-train.md` — `control-room` → `main` release train
