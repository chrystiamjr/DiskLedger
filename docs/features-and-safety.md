# Features, Safety Model & macOS Caveats

## Features

- **Explicit Start Scan + Circular Progress UI:** Opens cleanly without auto-scanning; runs a unified read-only scan across selected storage groups + `.hprof` dumps with a live progress ring, active path readout, and cancel support that preserves partial results.
- **Visual Risk Indicators & Color Legend:** Clickable **`? Cores`** popover at the top of the list explains blue (reversible quarantine), red (critical protected — e.g. `Docker.raw`, `.qcow2`, `/System`, `.git`, backups), and gray (protected/guided) bars, paired with explicit "do not delete" warnings and safe alternatives in the Inspector.
- **Persistent Settings (`~/.config/diskledger/settings.json`):** Configure what to scan (category toggles + `.hprof`), where to scan (extra directories via native macOS folder picker + exclusions), scan limits (time budget, per-area timeout, overview depth `0`/`1`, minimum display size), and what counts as a "large file" (`largeFileMiB`). Seeds automatically from legacy `~/.config/heap-sweeper/config.conf` if present.
- **Drill-down Inspection:** Compact breadcrumbs, child directories + large files (`>= largeFileMiB`), dedicated timeout retry (`120s`), and Finder reveal.
- **Backend Safety Policy (`internal/policy`):** Every path is classified into one of three action modes (`quarantine`, `guided`, or `readonly`) before display and re-evaluated before staging.
- **Two-Stage Reversible Quarantine (`internal/quarantine`):** Items are never deleted directly from their original location; they are staged into a same-volume quarantine directory first and can be restored byte-for-byte or explicitly purged later.
- **Append-Only Audit Log:** Every `STAGE`, `RESTORE`, and `PURGE` operation is recorded in `~/.local/state/diskledger/cleanup-YYYY-MM-DD.log`.

## Two-Stage Quarantine Safety Model

`DiskLedger` separates inspection from irreversible deletion:

1. **Policy gate (fail-closed):**
   - **Read-only (`readonly`):** Filesystem root (`/`), volume roots (`/Volumes/*`), `$HOME`, OS paths (`/System`, `/Library`, `/private/var/vm`, `/var/vm`, `/dev`, `/proc`, `/sys`), symlinks, live virtual filesystem mounts such as `~/OrbStack` (reported as 0 bytes and never traversed), repository metadata (`.git`), dirty or unverified coding-agent git worktrees (`git status --porcelain` non-empty or unavailable), and protected top-level home directories (`Downloads`, `Documents`, `Desktop`, `Movies`, `Pictures`, `Music`, `Workspace`, `.local`, `Library`, `Library/Caches`) cannot be staged directly.
   - **Guided-only (`guided`):** Tool-managed storage such as Docker Desktop (`com.docker.docker`, `Docker.raw`), OrbStack (`HUAQ24HBR6.dev.orbstack`, `data.img`), Colima/Lima (`~/.colima`, `~/.lima`, `diffdisk`), Xcode CoreSimulator & `DerivedData`, local AI/LLM model stores and caches (Ollama, Hugging Face, LM Studio, PyTorch/MLX), modern package stores (`uv`, `pnpm`, `bun`, `cargo` `CARGO_HOME` + Rust `target/`, `go` `GOCACHE`/`GOMODCACHE`, `ms-playwright`, `brew --cache`), verified-clean coding-agent git worktrees (Claude Code, Codex, Cursor), `.qcow2` virtual disks, backups, and `/Applications` is blocked from direct quarantine and surfaced with safe copy-only runtime commands (including `--dry-run` / `prune` commands such as `uv cache prune`, `pnpm store prune`, `bun pm cache prune --dry-run`, `bun pm cache prune --max-age 30`, `go clean -n -cache`, `brew cleanup --dry-run`, and `git worktree remove` only for verified-clean worktrees). DiskLedger never suggests `bun pm cache rm` (which breaks `<cache>/links/`), never enables direct quarantine on active VM disk images, and never runs `docker run --privileged`. Partial quarantine inside Hugging Face Hub (`~/.cache/huggingface/hub`, `HF_HUB_CACHE`, `$HF_HOME/hub`) is strictly prohibited because it breaks content-addressed `blobs/` and relative `snapshots/` symlinks.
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

- **What to scan (`presets`):** toggles for Containers (Docker Desktop, OrbStack, Colima/Lima), Xcode & CoreSimulator (`CoreSimulator` + `DerivedData`), Local AI / LLM Models & Caches, Modern Package Stores (`uv`, `pnpm`, `bun`, `cargo`, `go`, `ms-playwright`, `brew`), Coding Agent Git Worktrees (Claude Code, Codex, Cursor), Applications, Build Caches, User Caches, Personal Folders, and JVM `.hprof` dumps
- **Where to scan (`customRoots`, `dumpScanFolders`, `excludedPatterns`):** extra folders added via the native macOS picker, `.hprof` search paths, and excluded directory/file patterns
- **Limits (`budgetSeconds`, `areaTimeoutSeconds`, `overviewDepth`, `maxChildren`, `minDisplayMiB`):** overall time budget, per-area timeout, depth (`0` = root, `1` = immediate children), child cap, and display filter
- **Large files & dumps (`largeFileMiB`, `includeLargeFilesByDefault`, `dumpMinSizeMB`, `dumpMinAgeDays`, `appDetection`):** threshold for what counts as a large file and `.hprof` filtering rules

Other state paths used by DiskLedger:

- **Legacy config fallback (read-only seed):** `~/.config/heap-sweeper/config.conf` (`scan_folders`, `min_age_days`, `min_size_mb`, `excluded_patterns`, `app_detection`)
- **Quarantine root & manifest:** `~/.local/state/diskledger/quarantine/manifest.jsonl` (respects `XDG_STATE_HOME`)
- **Daily audit log:** `~/.local/state/diskledger/cleanup-YYYY-MM-DD.log`

## APFS & macOS Caveats

- **Allocated, Private / Reclaimable, and logical size / limit:** On macOS APFS, the scanner uses `getattrlistbulk(2)` / `getattrlist(2)` (with automatic `lstat` fallback on non-APFS or non-macOS systems) to report allocated disk blocks (`ATTR_FILE_ALLOCSIZE` / `st_blocks * 512`), immediately reclaimable private bytes (`ATTR_CMNEXT_PRIVATESIZE`, discounting blocks shared by APFS clones and local snapshots), and logical size (`ATTR_FILE_DATALENGTH` / `st_size`) for both files and directories. Sparse VM disks (such as Docker `Docker.raw`, OrbStack `data.img` with a ~8 TB apparent logical limit, or Colima/Lima `diffdisk`) show **Logical limit** vs. **Allocated blocks** in the Inspector so physical SSD usage is clear; `~/OrbStack` is explicitly marked as a 0-byte virtual mount and never traversed.
- **APFS clones & local snapshots:** When blocks are retained by APFS clones or local Time Machine snapshots, **Private / Reclaimable** is lower than **Allocated**, highlighting how much space deleting the item would free immediately. You can inspect local snapshots in the Snapshots panel or with `tmutil listlocalsnapshots /`.
- **Hard links, symlinks, and mount boundaries:** Hard links are deduplicated by `(dev, ino)` during directory measurement so shared blocks are not double-counted. Symlinks are never followed and mount points (`st_dev` changes) are never crossed.
- **macOS TCC permissions:** Protected directories (e.g., `~/Library/Mail`, `~/Library/Safari`) report `permission_denied` distinctly from `timeout`. Grant **Full Disk Access** to `DiskLedger.app` in **System Settings → Privacy & Security → Full Disk Access** when you want to measure them.
- **Ollama GUI `launchctl setenv` override:** On macOS, Ollama GUI reads `OLLAMA_MODELS` from `launchd` (`launchctl setenv OLLAMA_MODELS <dir>`) rather than shell profile files. DiskLedger checks `launchctl getenv OLLAMA_MODELS` in read-only mode and alerts in the Inspector when an override applies so Terminal `ollama rm` commands target the same directory.
- **Same-volume quarantine:** Staging requires the target and `~/.local/state/diskledger/quarantine` to reside on the same filesystem volume so every move is atomic and reversible.
