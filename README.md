# heap-sweeper

Native macOS desktop application built with Go, Wails v2, and Svelte 5 for safe disk diagnostics, JVM heap dump (`.hprof`) cleanup, and two-stage reversible quarantine.

`heap-sweeper` measures high-impact developer storage areas (Docker, Xcode CoreSimulator, Gradle, npm/Yarn, caches, Downloads, Workspace, Applications), lets you drill down into subdirectories and large files, detects orphaned `.hprof` heap dumps by originating IDE/tool, and enforces a strict backend safety policy before any file is moved or removed.

## Features

- **Concurrent storage overview:** Bounded-worker, time-budgeted scanner for common macOS developer storage roots with live streaming progress and cancellation.
- **Drill-down inspection:** Inspect child directories and optional large files (`>= minFileMiB`), retry timed-out areas with a dedicated budget, and reveal any existing item in Finder.
- **JVM heap dump scanner:** Finds `*.hprof` files using `~/.config/heap-sweeper/config.conf` (`scan_folders`, `min_age_days`, `min_size_mb`, `excluded_patterns`, `app_detection`) and identifies the originating app (JetBrains IDEs, Android Studio, Eclipse, Gradle, Maven, Tomcat, Jenkins, and more).
- **Backend safety policy (`internal/policy`):** Every path is classified into one of three action modes (`quarantine`, `guided`, or `readonly`) before display and re-evaluated before staging.
- **Two-stage reversible quarantine (`internal/quarantine`):** Items are never deleted directly from their original location; they are staged into a same-volume quarantine directory first and can be restored byte-for-byte or explicitly purged later.
- **Append-only audit log:** Every `STAGE`, `RESTORE`, and `PURGE` operation is recorded in `~/.local/state/heap-sweeper/cleanup-YYYY-MM-DD.log`.

## Prerequisites

- **macOS** (Apple Silicon or Intel) with Xcode Command Line Tools (`xcode-select --install`)
- **Go 1.26+**
- **Node.js 22+** and **pnpm 10+**
- **Wails v2 CLI:**
  ```bash
  go install github.com/wailsapp/wails/v2/cmd/wails@latest
  ```
  Ensure `$(go env GOPATH)/bin` (usually `~/go/bin`) is on your `PATH`.

## Development

Install frontend dependencies once:

```bash
cd frontend && pnpm install
```

Run the app in live-reload development mode:

```bash
wails dev
```

## Production Build

Build the unsandboxed macOS `.app` bundle:

```bash
wails build
```

Output bundle: `build/bin/heap-sweeper.app`.

If you have already run `cd frontend && pnpm build` and want to build offline without running `go mod tidy` or reinstalling frontend packages:

```bash
wails build -m -nosyncgomod -s
```

## Testing

Run the full Go test suite (including race detector and end-to-end controlled lifecycle test):

```bash
go test -race ./...
```

Run frontend unit tests, Svelte/TypeScript typechecks, and production bundle verification:

```bash
cd frontend && pnpm test && pnpm check && pnpm build
```

CI runs these checks on `macos-latest` on every push and pull request. See `.github/workflows/ci.yml`.

## Two-Stage Quarantine Safety Model

`heap-sweeper` separates inspection from irreversible deletion:

1. **Policy gate (fail-closed):**
   - **Read-only (`readonly`):** Filesystem root (`/`), volume roots (`/Volumes/*`), `$HOME`, OS paths (`/System`, `/Library`, `/private/var/vm`, `/dev`, `/proc`, `/sys`), symlinks, repository metadata (`.git`), and protected top-level home directories (`Downloads`, `Documents`, `Desktop`, `Movies`, `Pictures`, `Music`, `Workspace`, `Library`, `Library/Caches`) cannot be staged directly.
   - **Guided-only (`guided`):** Tool-managed storage such as Docker data (`com.docker.docker`), Xcode CoreSimulator, `.qcow2` virtual disks, backups, and `/Applications` is blocked from direct quarantine and surfaced with safe inspection guidance (e.g., `docker system df`, `xcrun simctl list`).
   - **Quarantine-eligible (`quarantine`):** Safe individual items and subdirectories inside allowed roots pass an additional stage-time check (`policy.EvaluateForStage`) that verifies non-symlink status and checks bounded descendants for protected `.git`, `.qcow2`, or backup markers.

2. **Stage 1 — Move to quarantine:**
   - Eligible items are moved via atomic same-volume `os.Rename` into `~/.local/state/heap-sweeper/quarantine/<batch-id>/`.
   - Metadata is appended to `~/.local/state/heap-sweeper/quarantine/manifest.jsonl` and a `STAGE` line is written to `cleanup-YYYY-MM-DD.log`.
   - Cross-volume moves (`EXDEV`) are rejected rather than copied-and-deleted.

3. **Restore (undo):**
   - Moves the item back to its original path, recreating missing parent directories if needed.
   - Refuses to overwrite (`ErrDestinationExists`) if a file or directory now occupies the original path.
   - Appends a `RESTORE` entry to `cleanup-YYYY-MM-DD.log`.

4. **Stage 2 — Permanent purge:**
   - Requires explicit confirmation in the Quarantine view.
   - Verifies strict symlink-resolved containment inside `~/.local/state/heap-sweeper/quarantine/` before calling `os.RemoveAll`, rejecting `..`, symlinks, `manifest.jsonl`, or any path outside the quarantine root.
   - Appends a `PURGE` entry to `cleanup-YYYY-MM-DD.log` and removes empty batch directories.

## APFS & macOS Caveats

- **Allocated vs. logical size:** The scanner reports allocated disk blocks (`st_blocks * 512`) alongside logical file size (`st_size`). Sparse files (such as VM disks or databases) can show much smaller allocated sizes than their logical sizes.
- **APFS clones & local snapshots:** Purging files frees their blocks only when no APFS clone or local Time Machine snapshot still references them. macOS may also hold space as purgeable until the OS reclaims it. You can inspect local snapshots with `tmutil listlocalsnapshots /`.
- **Hard links, symlinks, and mount boundaries:** Hard links are deduplicated by `(dev, ino)` during directory measurement so shared blocks are not double-counted. Symlinks are never followed and mount points (`st_dev` changes) are never crossed.
- **macOS TCC permissions:** Protected directories (e.g., `~/Library/Mail`, `~/Library/Safari`, or external app containers) report `permission_denied` distinctly from `timeout`. Because `heap-sweeper.app` is built unsandboxed, granting **Full Disk Access** to `heap-sweeper.app` in **System Settings → Privacy & Security → Full Disk Access** allows measuring TCC-protected folders when needed.
- **Same-volume quarantine:** Staging requires the target and `~/.local/state/heap-sweeper/quarantine` to reside on the same filesystem volume so every move is atomic and reversible.

## Configuration & State

- **Config file (optional):** `~/.config/heap-sweeper/config.conf` (respects `XDG_CONFIG_HOME`)
  - Keys: `scan_folders`, `min_age_days`, `min_size_mb`, `excluded_patterns`, `app_detection`
- **Quarantine root & manifest:** `~/.local/state/heap-sweeper/quarantine/manifest.jsonl` (respects `XDG_STATE_HOME`)
- **Daily audit log:** `~/.local/state/heap-sweeper/cleanup-YYYY-MM-DD.log`

## Architecture

- `main.go` — Wails v2 desktop entry point with embedded `frontend/dist` assets
- `internal/bridge` — Wails-bound `App` methods (`StartOverview`, `InspectRoot`, `RetryArea`, `ScanDumps`, `CancelScan`, `ListQuarantine`, `StageToQuarantine`, `RestoreFromQuarantine`, `PurgeQuarantine`, `GetVolumeInfo`, `RevealInFinder`) and event streaming
- `internal/scanner` — Concurrent bounded-worker scanner, APFS/hard-link accounting, TCC & timeout classification, `.hprof` finder
- `internal/policy` — Fail-closed path classification and stage-time safety validator
- `internal/quarantine` — Same-volume atomic staging, JSONL manifest folding, safe restore, containment-checked purge, and audit logging
- `internal/classify` — Storage area categorization, review priority, and JVM app detection heuristics
- `internal/config` — `config.conf` parser and defaults
- `frontend/` — Svelte 5 + TypeScript + Vite UI

## License

MIT — see [LICENSE](LICENSE).
