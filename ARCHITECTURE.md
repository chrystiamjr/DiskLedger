# DiskLedger Architecture

DiskLedger is a single-binary macOS desktop application built with **Go + Wails v2** on the backend and **Svelte 5 + TypeScript + Vite** on the frontend.

## Design Principles

1. **Single safety authority:** `internal/policy` is the sole decision point for whether a path is `quarantine`, `guided`, or `readonly`. The frontend only renders backend decisions and never overrides eligibility.
2. **Read-only by default:** Launching the app performs zero filesystem scans and zero mutations. Scans start only when explicitly requested, and mutations occur only through the two-stage quarantine manager.
3. **Fail-closed containment:** Scanning never follows symlinks or crosses mount points; staging verifies non-symlink status and bounded descendants for protected markers (`.git`, `.qcow2`, backups); purging verifies symlink-resolved containment inside the quarantine root.

## Data Flow

```mermaid
flowchart LR
  UI["Svelte 5 UI (frontend/)"] -- "Wails RPC" --> Bridge["internal/bridge (App)"]
  Bridge -- "Events: scan:progress / scan:observation / scan:done / quarantine:updated" --> UI
  Bridge --> Config["internal/config (settings.json / legacy config.conf)"]
  Bridge --> Scanner["internal/scanner (APFS / TCC / .hprof)"]
  Bridge --> Quarantine["internal/quarantine (manifest.jsonl / audit log)"]
  Scanner --> Classify["internal/classify"]
  Scanner --> Policy["internal/policy"]
  Quarantine --> Classify
  Quarantine --> Policy
```

## Module Layout

### Go Backend

- `main.go` — Wails v2 desktop entry point embedding `frontend/dist` and binding `bridge.App`.
- `internal/bridge` — Wails-bound RPC layer (`StartFullScan`, `StartOverview`, `InspectRoot`, `RetryArea`, `ScanDumps`, `CancelScan`, `GetSettings`, `SaveSettings`, `ResetSettings`, `SelectDirectory`, `ListQuarantine`, `StageToQuarantine`, `RestoreFromQuarantine`, `PurgeQuarantine`, `ListScanHistory`, `CompareScans`, `ExportDiagnosticReport`, `ListLocalSnapshots`, `GetVolumeInfo`, `RevealInFinder`) and event streaming.
- `internal/scanner` — Bounded-worker concurrent filesystem scanner using a portable `fsWalker` abstraction (`getattrlistbulk(2)`/`getattrlist(2)` on macOS with automatic `os.ReadDir`/`os.Lstat` cross-platform fallback), measuring allocated blocks (`ATTR_FILE_ALLOCSIZE` / `st_blocks * 512`), APFS exclusive/private size (`ATTR_CMNEXT_PRIVATESIZE`), and logical size (`ATTR_FILE_DATALENGTH` / `st_size`) for both files and directories, deduplicating hard links by `(dev, ino)`, short-circuiting `~/OrbStack` as a 0-byte virtual mount without traversal, separating macOS TCC `permission_denied` from `timeout`, and discovering `.hprof` dumps while excluding quarantine state directories.
- `internal/policy` — Fail-closed path classification (`Evaluate`) and stage-time deep guard (`EvaluateForStage`) checking symlinks, protected system/home roots, nested `.git`, Docker/OrbStack/Colima/Lima VM disks (`Docker.raw`, `data.img`, `diffdisk`, `.qcow2`) and `~/OrbStack` mount, Xcode CoreSimulator and `DerivedData`, local AI/LLM model stores (blocking partial quarantine inside Hugging Face Hub), modern package stores (`uv`, `pnpm`, `bun`, `cargo`, `go`, `ms-playwright`, `brew`), coding-agent git worktrees (strictly read-only when dirty or unverified), and backups.
- `internal/quarantine` — Same-volume atomic `os.Rename` staging into `~/.local/state/diskledger/quarantine/<batch-id>/`, append-only JSONL manifest folding (`manifest.jsonl`), non-overwriting restore (`ErrDestinationExists`), containment-checked purge, legacy `~/.local/state/heap-sweeper` protection, and daily audit logs (`cleanup-YYYY-MM-DD.log`).
- `internal/classify` — Storage category classification, review priority ordering, read-only/copy-only inspection and cleanup hints (including Docker Desktop, OrbStack, Colima/Lima, Xcode CoreSimulator/`DerivedData`, local AI/LLM model ecosystems with env/`launchctl` override resolution, modern package stores + bounded Rust `target/` discovery, and coding-agent git worktrees with read-only `git status --porcelain` cleanliness verification), and JVM `.hprof` originating app detection.
- `internal/config` — Atomic `settings.json` persistence (`~/.config/diskledger/settings.json`), bounds/path validation, and read-only seeding from legacy `~/.config/heap-sweeper/config.conf`.
- `internal/report` — Redacted `schemaVersion: "1"` JSON/Markdown diagnostic report export, bounded local scan history (`~/.local/state/diskledger/history/`, max 20 snapshots, symlink-safe atomic writes), and deterministic before-vs-after diff computation.

### Frontend (`frontend/`)

- `src/App.svelte` — Root state coordinator subscribing to Wails events (`scan:*`, `quarantine:updated`, `history:updated`), managing tabs (`Visão Geral`, `Dumps .hprof`, `Quarentena`, `Histórico`, `Configurações`), drill-down stack, and light/dark system theme.
- `src/components/ScanHub.svelte` — Clean launch screen with uniform idle ring and SVG circular progress indicator (`%`, phase, live path, stop preserving partials).
- `src/components/AreaList.svelte` — Proportional usage list with compact leaf breadcrumbs, `? Cores` legend popover, critical red bars/tags, non-overlapping multi-select, and attention/retry rows.
- `src/components/Inspector.svelte` — Detail pane showing allocated vs. logical size, sparse-file and APFS notes, critical "do not delete" warnings, read-only guided commands, and quarantine actions.
- `src/components/QuarantineView.svelte` — Reversible quarantine inventory with restore and explicit two-step purge confirmation.
- `src/components/HistoryView.svelte` — Local Before-vs-After scan comparison tab showing reclaimed volume space, measured area deltas, and per-path growth/shrink filters.
- `src/components/SettingsView.svelte` — Persistent preferences editor wired to `GetSettings`, `SaveSettings`, `ResetSettings`, and native macOS `SelectDirectory`.
- `src/lib/` — Pure, unit-tested formatting, path-overlap, risk-warning, and scan-state helpers (`94%+` coverage).

### Validation & Acceptance Tooling

- `cmd/e2e-driver` — Isolated Go E2E driver exercising real `bridge`/`scanner`/`policy`/`quarantine` workflows inside temporary directories.
- `scripts/` — Contract-driven validation runner (`verify-validation.mjs`), comparable coverage baseline builder (`prepare-validation-baseline.mjs`), immutable human-review verifier (`human-review-*.mjs`), and E2E contract validator (`scripts/e2e/`).
