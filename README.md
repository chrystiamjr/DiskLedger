# DiskLedger

Native macOS desktop application built with Go, Wails v2, and Svelte 5 for safe disk diagnostics, JVM heap dump (`.hprof`) cleanup, and two-stage reversible quarantine.

`DiskLedger` (formerly `heap-sweeper`) opens on an explicit **Iniciar Varredura** hub with a circular progress indicator, measures high-impact developer storage areas (Docker, Xcode CoreSimulator, Gradle, npm/Yarn, caches, Downloads, Workspace, Applications, and custom folders), lets you configure scope/depth/thresholds in **Configurações**, detects orphaned `.hprof` heap dumps by originating IDE/tool, and enforces a strict backend safety policy before any file is moved or removed.

## Download & Install (macOS)

1. Download the latest `DiskLedger-v*-macos-universal.zip` from **[GitHub Releases](https://github.com/chrystiamjr/DiskLedger/releases/latest)**.
2. Unzip the archive and drag `DiskLedger.app` into `/Applications`.
3. Because community releases are not Apple Developer notarized yet, clear the macOS quarantine attribute on first launch:
   ```bash
   xattr -dr com.apple.quarantine /Applications/DiskLedger.app
   ```
4. *(Optional)* Verify the archive checksum against `SHA256SUMS.txt` from the same release:
   ```bash
   shasum -a 256 -c SHA256SUMS.txt
   ```
5. *(Optional)* To measure macOS TCC-protected directories (such as `~/Library/Mail` or `~/Library/Safari`), grant **Full Disk Access** to `DiskLedger.app` in **System Settings → Privacy & Security → Full Disk Access**.

## Features

- **Explicit Start Scan + Circular Progress UI:** Opens cleanly without auto-scanning; runs a unified read-only scan across selected storage groups + `.hprof` dumps with a live progress ring, active path readout, and cancel support that preserves partial results.
- **Visual Risk Indicators & Color Legend:** Clickable **`? Cores`** popover at the top of the list explains blue (reversible quarantine), red (critical protected — e.g. `Docker.raw`, `.qcow2`, `/System`, `.git`, backups), and gray (protected/guided) bars, paired with explicit "do not delete" warnings and safe alternatives in the Inspector.
- **Persistent Settings (`~/.config/diskledger/settings.json`):** Configure what to scan (category toggles + `.hprof`), where to scan (extra directories via native macOS folder picker + exclusions), scan limits (time budget, per-area timeout, overview depth `0`/`1`, minimum display size), and what counts as a "large file" (`largeFileMiB`). Seeds automatically from legacy `~/.config/heap-sweeper/config.conf` if present.
- **Drill-down inspection:** Compact breadcrumbs, child directories + large files (`>= largeFileMiB`), dedicated timeout retry (`120s`), and Finder reveal.
- **Backend safety policy (`internal/policy`):** Every path is classified into one of three action modes (`quarantine`, `guided`, or `readonly`) before display and re-evaluated before staging.
- **Two-stage reversible quarantine (`internal/quarantine`):** Items are never deleted directly from their original location; they are staged into a same-volume quarantine directory first and can be restored byte-for-byte or explicitly purged later.
- **Append-only audit log:** Every `STAGE`, `RESTORE`, and `PURGE` operation is recorded in `~/.local/state/diskledger/cleanup-YYYY-MM-DD.log`.

## Two-Stage Quarantine Safety Model

`DiskLedger` separates inspection from irreversible deletion:

1. **Policy gate (fail-closed):**
   - **Read-only (`readonly`):** Filesystem root (`/`), volume roots (`/Volumes/*`), `$HOME`, OS paths (`/System`, `/Library`, `/private/var/vm`, `/var/vm`, `/dev`, `/proc`, `/sys`), symlinks, repository metadata (`.git`), and protected top-level home directories (`Downloads`, `Documents`, `Desktop`, `Movies`, `Pictures`, `Music`, `Workspace`, `.local`, `Library`, `Library/Caches`) cannot be staged directly.
   - **Guided-only (`guided`):** Tool-managed storage such as Docker data (`com.docker.docker`), Xcode CoreSimulator, `.qcow2` virtual disks, backups, and `/Applications` is blocked from direct quarantine and surfaced with safe read-only inspection guidance (e.g., `docker system df`, `xcrun simctl runtime list`).
   - **Quarantine-eligible (`quarantine`):** Safe individual items and subdirectories inside allowed roots pass an additional stage-time check (`policy.EvaluateForStage`) that verifies non-symlink status and checks bounded descendants for protected `.git`, `.qcow2`, or backup markers.

2. **Stage 1 — Move to quarantine:**
   - Eligible items are moved via atomic same-volume `os.Rename` into `~/.local/state/diskledger/quarantine/<batch-id>/`.
   - Metadata is appended to `~/.local/state/diskledger/quarantine/manifest.jsonl` and a `STAGE` line is written to `cleanup-YYYY-MM-DD.log`.
   - Cross-volume moves (`EXDEV`) are rejected rather than copied-and-deleted.

3. **Restore (undo):**
   - Moves the item back to its original path, recreating missing parent directories if needed.
   - Refuses to overwrite (`ErrDestinationExists`) if a file or directory now occupies the original path.
   - Appends a `RESTORE` entry to `cleanup-YYYY-MM-DD.log`.

4. **Stage 2 — Permanent purge:**
   - Requires explicit confirmation in the Quarantine view.
   - Verifies strict symlink-resolved containment inside `~/.local/state/diskledger/quarantine/` before calling `os.RemoveAll`, rejecting `..`, symlinks, `manifest.jsonl`, or any path outside the quarantine root.
   - Appends a `PURGE` entry to `cleanup-YYYY-MM-DD.log` and removes empty batch directories.

## Configuration & State

All scan preferences can be edited inside the app via the **Configurações** tab and are saved atomically to `~/.config/diskledger/settings.json` (respecting `XDG_CONFIG_HOME`):

- **What to scan (`presets`):** toggles for Docker, Xcode Simulators, Applications, Build Caches, User Caches, Personal Folders, and JVM `.hprof` dumps
- **Where to scan (`customRoots`, `dumpScanFolders`, `excludedPatterns`):** extra folders added via the native macOS picker, `.hprof` search paths, and excluded directory/file patterns
- **Limits (`budgetSeconds`, `areaTimeoutSeconds`, `overviewDepth`, `maxChildren`, `minDisplayMiB`):** overall time budget, per-area timeout, depth (`0` = root, `1` = immediate children), child cap, and display filter
- **Large files & dumps (`largeFileMiB`, `includeLargeFilesByDefault`, `dumpMinSizeMB`, `dumpMinAgeDays`, `appDetection`):** threshold for what counts as a large file and `.hprof` filtering rules

Other paths used by DiskLedger:

- **Legacy config fallback (read-only seed):** `~/.config/heap-sweeper/config.conf` (`scan_folders`, `min_age_days`, `min_size_mb`, `excluded_patterns`, `app_detection`)
- **Quarantine root & manifest:** `~/.local/state/diskledger/quarantine/manifest.jsonl` (respects `XDG_STATE_HOME`)
- **Daily audit log:** `~/.local/state/diskledger/cleanup-YYYY-MM-DD.log`

## APFS & macOS Caveats

- **Allocated vs. logical size:** The scanner reports allocated disk blocks (`st_blocks * 512`) alongside logical file size (`st_size`). Sparse files (such as VM disks or databases) can show much smaller allocated sizes than their logical sizes.
- **APFS clones & local snapshots:** Purging files frees their blocks only when no APFS clone or local Time Machine snapshot still references them. You can inspect local snapshots with `tmutil listlocalsnapshots /`.
- **Hard links, symlinks, and mount boundaries:** Hard links are deduplicated by `(dev, ino)` during directory measurement so shared blocks are not double-counted. Symlinks are never followed and mount points (`st_dev` changes) are never crossed.
- **Same-volume quarantine:** Staging requires the target and `~/.local/state/diskledger/quarantine` to reside on the same filesystem volume so every move is atomic and reversible.

## Building from Source

### Prerequisites

- **macOS** (Apple Silicon or Intel) with Xcode Command Line Tools (`xcode-select --install`)
- **Go 1.26+**
- **Node.js 22+** and **pnpm 10+**
- **Wails v2 CLI:**
  ```bash
  go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2
  ```
  Ensure `$(go env GOPATH)/bin` (usually `~/go/bin`) is on your `PATH`.

### Run & Build

```bash
git clone https://github.com/chrystiamjr/DiskLedger.git
cd DiskLedger
cd frontend && pnpm install && cd ..

# Live-reload development mode:
wails dev

# Production macOS .app bundle (output: build/bin/DiskLedger.app):
wails build
```

## Architecture

- `main.go` — Wails v2 desktop entry point with embedded `frontend/dist` assets
- `internal/bridge` — Wails-bound `App` methods and event streaming
- `internal/scanner` — Concurrent bounded-worker scanner, APFS/hard-link accounting, TCC & timeout classification, `.hprof` finder
- `internal/policy` — Fail-closed path classification and stage-time safety validator
- `internal/quarantine` — Same-volume atomic staging, JSONL manifest folding, safe restore, containment-checked purge, and audit logging
- `internal/classify` — Storage area categorization, review priority, and JVM app detection heuristics
- `internal/config` — `settings.json` atomic persistence and legacy `config.conf` parser
- `frontend/` — Svelte 5 + TypeScript + Vite UI (`ScanHub`, `AreaList`, `Inspector`, `QuarantineView`, `SettingsView`)
- `cmd/e2e-driver` & `scripts/` — Deterministic E2E acceptance driver, validation policy runner, and human-review workflow

## Contributing

Contributions are welcome. Before opening a pull request:

1. **Enable local Git hooks** (Conventional Commits + pre-commit checks):
   ```bash
   git config core.hooksPath .githooks
   ```
2. **Preserve the safety boundary:** `internal/policy` is the single authority for eligibility (`quarantine`, `guided`, `readonly`). Never bypass `policy.EvaluateForStage`, never follow symlinks during scanning or staging, and keep guided commands strictly read-only.
3. **Isolate filesystem tests:** Every test must operate inside `t.TempDir()` — never touch real user directories.
4. **Run the validation policy locally** (see [Testing Playbook](docs/engineering/testing-playbook.md) and [Human Review Delivery](docs/engineering/human-review-delivery.md)):
   ```bash
   node scripts/verify-validation.mjs --base origin/main --out /tmp/diskledger-validation --allow-dirty
   ```
5. **Keep UI changes sober and macOS-native:** Follow the semantic tokens in `frontend/src/styles/tokens.css` (supporting both light and dark modes).

## License

MIT — see [LICENSE](LICENSE).
