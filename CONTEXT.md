# DiskLedger Domain Context

Canonical domain glossary for **DiskLedger** (macOS desktop storage diagnostics utility). Architecture terms follow `/codebase-design` (**module**, **interface**, **depth**, **seam**, **adapter**, **leverage**, **locality**).

## Core Domain Concepts

- **Observation**: A measured or attempted filesystem entry produced by a scan (allocated blocks, APFS private/exclusive bytes, logical size, category, risk, action mode, eligibility, guided commands, and notice metadata).
- **Policy Authority (`internal/policy`)**: The sole decision point for whether any path is `quarantine`, `guided`, or `readonly`, and whether it is `CriticalProtected`. No frontend module or scanner helper may override a policy decision.
- **Classification (`internal/classify`)**: Pure descriptive identification of a path's storage ecosystem (container VM disks, Xcode simulators/DerivedData, local AI/LLM caches, modern package stores, coding-agent git worktrees, JVM `.hprof` dumps, caches, personal files) and its read-only/copy-only guidance facts.
- **Guided Mode (`guided`)**: A read-only posture for externally managed storage (Docker, OrbStack, Colima, Lima, Xcode, Hugging Face Hub, Ollama, uv, pnpm, Bun, Cargo, Go, Playwright, Homebrew, clean git worktrees) where direct quarantine is blocked and copy-only native CLI commands are surfaced instead.
- **Quarantine (`internal/quarantine`)**: Two-stage reversible staging via same-volume atomic `os.Rename` into `~/.local/state/diskledger/quarantine/<batch-id>/`, tracked by an append-only JSONL manifest (`manifest.jsonl`), non-overwriting restore, and containment-checked permanent purge.
- **Scan History & Diff (`internal/report`)**: Bounded local retention (max 20) of privacy-redacted `schemaVersion: "1"` JSON scan documents under `~/.local/state/diskledger/history/`, compared deterministically (Before vs After) to confirm reclaimed space.
- **Safe Path Primitives (`internal/safepath`)**: Fail-closed filesystem containment, symlink-ancestor inspection (accounting for macOS `/var`, `/tmp`, `/etc` root symlinks), home expansion, path overlap algebra, and atomic temp-file writes shared across Go modules.
- **Volume Snapshot**: Read-only capacity metrics (`totalBytes`, `usedBytes`, `availableBytes`) for the volume hosting the user's home directory, paired with APFS local snapshot inspection (`tmutil`) when explaining purgeable space.

## Non-Negotiable Invariants

1. **Read-only by default**: Startup performs zero filesystem scans and zero filesystem mutations.
2. **Fail-closed containment**: Never follow symlinks (`FSOPT_NOFOLLOW`/`O_NOFOLLOW`/`os.Lstat`), never cross mount points, and reject unverified state (e.g. unverified git worktrees stay strictly `readonly`).
3. **Single safety authority**: All safety decisions originate in `internal/policy`; the frontend only maps backend keys to localized strings.
4. **Isolated tests**: Every automated test runs inside `t.TempDir()` or temporary directories — never real user paths.
