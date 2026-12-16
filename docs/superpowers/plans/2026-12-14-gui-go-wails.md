# heap-sweeper (100% Go + Wails v2) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Migrate `heap-sweeper` completely to a sober, native-feeling macOS desktop app in Go + Wails v2 + Svelte + TypeScript at the repository root, delivering progressive disk diagnosis, clickable drill-down/timeout retry, on-demand `.hprof` review, and 2-stage reversible quarantine cleanup, then cleanly retire the legacy Bash CLI and Bats suite.

**Architecture:** The Go module (`go.mod`), Wails config (`wails.json`), and desktop entrypoint (`main.go`) live directly at the repository root. Deep Go packages (`internal/config`, `internal/classify`, `internal/policy`, `internal/scanner`, `internal/quarantine`, `internal/bridge`) own all filesystem, APFS measurement, safety blocklist, and rollback logic; a thin Svelte + TypeScript frontend (`frontend/`) styled with pure CSS tokens consumes `internal/bridge` RPCs and Wails streaming events. Existing Bash files (`bin/`, `lib/`, `tests/`, `install.sh`, `uninstall.sh`, `share/`) stay only as porting reference during Tasks 1–6 and are deleted cleanly in Task 7 along with updating CI and `README.md`.

**Tech Stack:** Go 1.25+, Wails v2 (stable), Svelte + TypeScript + Vite (`pnpm`), pure CSS custom properties (`tokens.css`), macOS Darwin (`syscall.Stat_t`, `syscall.Statfs_t`, `open -R`).

**Spec:** [2026-12-14-gui-go-wails-design.md](../specs/2026-12-14-gui-go-wails-design.md)

## Global Constraints

- Platform target for v1 is macOS (unsandboxed `.app`), with Go code structured cleanly for future Linux portability.
- Repository becomes 100% Go + Wails at root; legacy Bash CLI (`bin/`, `lib/`, `tests/`, `install.sh`, `uninstall.sh`, `share/`) is kept as reference until Task 7 and removed only after all Go + frontend + lifecycle tests pass.
- Never sum overlapping directory/file rows or claim guaranteed recoverable bytes on APFS; measure allocated bytes (`stat.Blocks * 512`) separately from logical bytes (`stat.Size`).
- `internal/policy` is the sole authority for quarantine eligibility; the UI never bypasses backend validation.
- Absolute blocklist (never eligible for quarantine/purge): `/`, `$HOME`, `/System`, `/private/var/vm`, `/Library`, `/Applications`, `*/.git` (and descendants), `*/com.docker.docker*`, `*/Docker.raw`, `*.qcow2`, `*/CoreSimulator*`, `*/Backups*`, `*.backupbundle`, `*.sparsebundle`, symlinks, and top-level personal roots (`~/Downloads`, `~/Documents`, `~/Desktop`, `~/Movies`, `~/Pictures`, `~/Music`, `~/Workspace`, `~/Library/Caches`).
- Guided external-tool commands must be read-only inspection commands only (`docker system df`, `xcrun simctl runtime list`, `xcrun simctl list devices unavailable`, `open /Applications`); `/System`, `/private/var/vm`, `/Library`, and `.git` offer no copyable command.
- Quarantine directory: `~/.local/state/heap-sweeper/quarantine/<batch-id>/` with JSONL manifest (`manifest.jsonl`) and audit log (`~/.local/state/heap-sweeper/cleanup-YYYY-MM-DD.log` using `<ISO_TS> STAGE|RESTORE|PURGE <path> <bytes> <category>`).
- Automated tests must never move, modify, or delete real user files; all filesystem tests run against `t.TempDir()`.
- Visual discipline (anti-AI-slop): pure CSS tokens (`#F5F5F7`/`#1C1C1E` canvas, `#FFFFFF`/`#242426` surface, `#0071E3`/`#0A84FF` accent, `#B25000`/`#FF9F0A` warn, `#D70015`/`#FF453A` danger), system UI font + monospace `tabular-nums`, zero neon/gradients/decorative card shadows.
- Commits use Conventional Commits with zero AI attribution trailers or mentions.

## Review Focus

1. **Symlink inside or pointing to protected paths** (e.g., `~/Downloads/evil-link -> /System` or symlinked root): `policy.Evaluate` rejects symlinks without following them; `scanner` emits `StatusSkippedSymlink` with zero bytes counted. *(Pinned in Tasks 2 & 3)*
2. **Eligible-looking directory containing a nested `.git` marker** (e.g., `~/Workspace/repo-a` or a folder containing `.git`): `policy.EvaluateForStage` detects the descendant `.git` marker and refuses staging before any `os.Rename`. *(Pinned in Task 2)*
3. **Restore collision when destination already exists** (e.g., Gradle recreated `~/.gradle/caches/modules-2` while the old copy sits in quarantine): `quarantine.Restore` returns `ErrDestinationExists` and leaves both copies untouched. *(Pinned in Task 4)*
4. **Corrupted manifest line or manually deleted quarantine item + Purge path escape**: `quarantine.List` skips malformed JSONL lines cleanly and marks missing files as `StatusMissing`; `quarantine.Purge` rejects any target whose resolved path is outside `QuarantineRoot`. *(Pinned in Task 4)*
5. **macOS TCC `EACCES`/`EPERM` vs. scan timeout**: unreadable directories (`0000`) emit `StatusPermissionDenied` (distinct from `StatusTimeout` and never reported as `StatusComplete` with 0 bytes). *(Pinned in Task 3)*

---

## File Structure

- `go.mod` — Go module (`github.com/envolvosystems/heap-sweeper`), Wails v2 dependency.
- `wails.json` — Wails v2 project configuration (`pnpm`, Svelte + TS frontend).
- `main.go` — Wails desktop entrypoint, embeds `frontend/dist`, binds `bridge.App`.
- `internal/config/config.go` — Read-only parser for `~/.config/heap-sweeper/config.conf` with compatible defaults.
- `internal/classify/classify.go` — Category, risk, review priority, hints, guided read-only commands, and 2-layer `.hprof` app detection.
- `internal/policy/policy.go` — Central safety gate (`Evaluate`, `EvaluateForStage`), blocklist, top-level root guards, and bounded `.git`/protected descendant check.
- `internal/scanner/scanner.go` — Concurrent streaming scanner (`Overview`, `InspectRoot`, `ScanDumps`), APFS block accounting, hard-link dedup, mount/symlink/TCC handling.
- `internal/scanner/volume_darwin.go` — `syscall.Statfs` volume capacity snapshot (`TotalBytes`, `UsedBytes`, `AvailableBytes`).
- `internal/quarantine/quarantine.go` — Atomic same-volume `Stage`, `List`, `Restore`, `Purge`, JSONL manifest persistence, and `cleanup-YYYY-MM-DD.log` audit writer.
- `internal/bridge/app.go` — Thin Wails RPC facade + injectable `Emitter` interface for unit testing without a GUI window.
- `frontend/src/styles/tokens.css` — Light/dark macOS design tokens and typography.
- `frontend/src/lib/format.ts` — Binary byte formatting (`KiB`/`MiB`/`GiB`) and home-relative path display.
- `frontend/src/lib/types.ts` — TypeScript mirrors of Go bridge structs.
- `frontend/src/components/Topbar.svelte` — Volume meter, segmented tabs (`Visão Geral`, `Dumps .hprof`, `Quarentena`), Rescan/Cancel controls.
- `frontend/src/components/AreaList.svelte` — Proportional bars, breadcrumbs, eligible checkboxes, inline `Retomar` for timeouts, `permission_denied` badge.
- `frontend/src/components/Inspector.svelte` — Full path, allocated vs. logical bytes, APFS caveat, single contextual action.
- `frontend/src/components/QuarantineView.svelte` — Retained-space banner, 1-click `Restaurar`, double-confirmed `Liberar espaço real…` modal.
- `frontend/src/App.svelte` — Top-level state wiring Wails bindings + streaming events.
- `.github/workflows/ci.yml` — Updated in Task 7 to run `go test -race ./...` + frontend `pnpm test && pnpm check && pnpm build`.
- `README.md` — Rewritten in Task 7 for the Go + Wails macOS app.
- Removed in Task 7: `bin/`, `lib/`, `tests/`, `install.sh`, `uninstall.sh`, `share/`.

---

### Task 1: Root Go Module, Config Reader & Classifier

**Files:**
- Create: `go.mod`
- Create: `internal/config/config.go`
- Create: `internal/config/config_test.go`
- Create: `internal/classify/classify.go`
- Create: `internal/classify/classify_test.go`

**Interfaces:**
- Consumes: reference rules from `lib/config.sh`, `lib/diagnose.sh`, and `lib/detect.sh`.
- Produces:
  - `config.Config{ScanFolders []string, MinAgeDays int, MinSizeMB int, ExcludedPatterns []string, AppDetection bool}`
  - `config.Load(configPath, homeDir string) (config.Config, error)`
  - `classify.Category` constants (`VirtualDisk`, `Simulators`, `DeveloperTools`, `CacheLocation`, `DevelopmentArtifacts`, `PossibleDump`, `Applications`, `PersonalFiles`, `Backups`, `RepositoryMetadata`, `System`, `Unknown`)
  - `classify.Risk` constants (`RiskHigh`, `RiskMedium`, `RiskLow`)
  - `classify.Result{Category Category, Risk Risk, ReviewPriority int, Hint string, GuidedCommand string}`
  - `classify.Path(path, homeDir string) classify.Result`
  - `classify.DetectHprofApp(path string, enabled bool) string`

- [ ] **Step 1: Initialize `go.mod` and write failing tests for `config` and `classify`**

Initialize `go.mod` with module `github.com/envolvosystems/heap-sweeper` and `go 1.25`.

In `internal/config/config_test.go`:
```go
func TestLoadDefaultsWhenFileMissing(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.conf"), "/Users/alice")
	if err != nil { t.Fatalf("unexpected err: %v", err) }
	// Expect ScanFolders: ["/Users/alice", "/tmp", "/var/tmp"], MinAgeDays: 7, MinSizeMB: 10,
	// ExcludedPatterns: ["node_modules", ".git"], AppDetection: true.
}

func TestLoadOverridesAndExpandsHome(t *testing.T) {
	// Write scan_folders=$HOME/work:/tmp, min_age_days=14, min_size_mb=50, app_detection=disabled
	// Assert values override defaults and $HOME expands to homeDir.
}
```

In `internal/classify/classify_test.go`:
```go
func TestClassifyKnownPaths(t *testing.T) {
	// Assert:
	// - "/Users/a/Library/Containers/com.docker.docker" -> VirtualDisk, RiskHigh, GuidedCommand == "docker system df"
	// - "/Users/a/Library/Developer/CoreSimulator" -> Simulators, RiskHigh, GuidedCommand == "xcrun simctl list devices unavailable"
	// - "/Library/Developer/CoreSimulator" -> Simulators, RiskHigh, GuidedCommand == "xcrun simctl runtime list"
	// - "/Users/a/.gradle/caches" -> DevelopmentArtifacts, RiskMedium, GuidedCommand == ""
	// - "/Users/a/Downloads/photo.raw" -> PersonalFiles (NOT VirtualDisk)
	// - "/Users/a/Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw" -> VirtualDisk
	// - "/System/Library" -> System, RiskHigh, GuidedCommand == ""
	// - "/Users/a/proj/.git" -> RepositoryMetadata, RiskHigh, GuidedCommand == ""
}

func TestDetectHprofApp(t *testing.T) {
	// Assert filename layer priority ("java_error_in_studio_12.hprof" -> "Android Studio",
	// "java_pid99.hprof" -> "JVM (jmap)"), path layer fallback (".../.gradle/foo.hprof" -> "Gradle daemon"),
	// unknown -> "Unknown", enabled=false -> "—".
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/config ./internal/classify`
Expected: FAIL (packages/functions undefined).

- [ ] **Step 3: Implement `internal/config/config.go` and `internal/classify/classify.go`**

- `config.Load`: start from defaults (`lib/config.sh:19-33`); if file exists, parse `key=value` lines (ignoring comments/blank lines), expand literal `$HOME` to `homeDir`, split `scan_folders` by `:` and `excluded_patterns` by `,`. Missing file returns defaults with `nil` error.
- `classify.Path`: port exact path matching order from `lib/diagnose.sh:164-214`, with `GuidedCommand` restricted strictly to read-only inspection commands (`docker system df`, `xcrun simctl runtime list`, `xcrun simctl list devices unavailable`, `open /Applications`), and empty string for `System`/`RepositoryMetadata`/caches.
- `classify.DetectHprofApp`: port Layer 1 filename + Layer 2 path patterns from `lib/detect.sh:13-87`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test -v ./internal/config ./internal/classify`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add go.mod internal/config internal/classify
git commit -m "feat: add Go config reader and storage/hprof classifier"
```

---

### Task 2: Central Safety Policy Engine (`internal/policy`)

**Files:**
- Create: `internal/policy/policy.go`
- Create: `internal/policy/policy_test.go`

**Interfaces:**
- Consumes: `classify.Path(path, homeDir string) classify.Result`
- Produces:
  - `policy.ActionMode` constants (`ModeQuarantine = "quarantine"`, `ModeGuided = "guided"`, `ModeReadOnly = "readonly"`)
  - `policy.Decision{Mode ActionMode, Eligible bool, Reason string, GuidedCommand string}`
  - `policy.Evaluate(path, kind, homeDir string) policy.Decision` (fast metadata/path check for UI display)
  - `policy.EvaluateForStage(path, homeDir string) (policy.Decision, error)` (filesystem-verified check before any `Stage`: `os.Lstat`, symlink rejection, canonical path check, and bounded descendant walk for `.git` / protected markers)

- [ ] **Step 1: Write failing tests covering blocklist, top-level roots, symlinks, and nested `.git` (Review Focus #1 & #2)**

In `internal/policy/policy_test.go`:
```go
func TestEvaluateBlocklistAndTopLevelRoots(t *testing.T) {
	// Assert Eligible == false for:
	// "/", home, "/System/Foo", "/private/var/vm/sleepimage", "/Library/Caches",
	// "/Applications", home+"/Downloads" (directory), home+"/Documents" (directory),
	// home+"/Workspace" (directory), home+"/Library/Caches" (directory),
	// home+"/Library/Containers/com.docker.docker", ".../Docker.raw", ".../disk.qcow2",
	// home+"/Library/Developer/CoreSimulator", home+"/repo/.git".
	// Assert GuidedCommand is "" for System/RepositoryMetadata and non-empty read-only cmd for Docker/CoreSimulator.
}

func TestEvaluateAllowsEligibleCachesDumpsAndDrilledFiles(t *testing.T) {
	// Assert Eligible == true, Mode == ModeQuarantine for:
	// - home+"/.gradle/caches/modules-2" (directory)
	// - home+"/Workspace/app/node_modules" (directory)
	// - home+"/Downloads/installer.dmg" (file)
	// - home+"/Downloads/photo.raw" (file — not Docker.raw)
	// - home+"/Library/Logs/JetBrains/java_error_in_idea.hprof" (file)
}

func TestEvaluateForStageRejectsSymlinkAndNestedGit(t *testing.T) {
	// Create temp home:
	// 1) symlink home/Downloads/link -> /System: assert Eligible == false, Reason mentions symlink.
	// 2) directory home/Workspace/my-repo containing .git/HEAD: assert Eligible == false, Reason mentions ".git".
	// 3) directory home/.gradle/caches/modules-2 with normal file: assert Eligible == true.
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/policy`
Expected: FAIL (package undefined).

- [ ] **Step 3: Implement `internal/policy/policy.go`**

- `Evaluate`: normalize path cleanly; reject `/`, `homeDir`, `..`, protected prefixes (`/System`, `/private/var/vm`, `/Library`, `/Applications`), protected markers (`.git`, `com.docker.docker`, `Docker.raw`, `*.qcow2`, `CoreSimulator`, `Backups*`, `*.backupbundle`, `*.sparsebundle`), and top-level roots (`~/Downloads`, `~/Documents`, `~/Desktop`, `~/Movies`, `~/Pictures`, `~/Music`, `~/Workspace`, `~/Library/Caches` when `kind == "directory"`). Allow individual files outside protected prefixes and artifact/cache subdirectories.
- `EvaluateForStage`: call `os.Lstat(path)` first (reject symlinks immediately without following); resolve `filepath.EvalSymlinks` on parent dir to detect symlinked ancestors; re-run `Evaluate` on resolved path; if directory, walk up to depth 4 / 10,000 entries checking for `.git`, `Docker.raw`, `*.qcow2`, or `CoreSimulator` — reject if any protected descendant is found or if walk hits an unreadable entry.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test -v ./internal/policy`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/policy
git commit -m "feat: add central safety policy with symlink and git guards"
```

---

### Task 3: Concurrent Streaming Scanner (`internal/scanner`)

**Files:**
- Create: `internal/scanner/types.go`
- Create: `internal/scanner/volume_darwin.go`
- Create: `internal/scanner/scanner.go`
- Create: `internal/scanner/scanner_test.go`

**Interfaces:**
- Consumes:
  - `classify.Path`, `classify.DetectHprofApp`
  - `policy.Evaluate`
  - `config.Config`
- Produces:
  - `scanner.Status` constants (`StatusComplete`, `StatusPartial`, `StatusTimeout`, `StatusPermissionDenied`, `StatusCancelled`, `StatusSkippedSymlink`, `StatusSkippedMount`, `StatusDuplicateHardlink`, `StatusNotScanned`)
  - `scanner.VolumeInfo{Path string, TotalBytes uint64, UsedBytes uint64, AvailableBytes uint64}` (`camelCase` JSON tags)
  - `scanner.Observation{ID string, Path string, DisplayPath string, Kind string, Status Status, Category classify.Category, Risk classify.Risk, ReviewPriority int, ActionMode policy.ActionMode, Eligible bool, Hint string, GuidedCommand string, Detail string, AllocatedBytes *int64, LogicalBytes *int64, HardLinks int, App string, ModTimeUnix int64, CanDrill bool}` (all exported fields use `camelCase` JSON tags so Wails v2 generates matching TypeScript properties, e.g., `json:"canDrill"`, `json:"allocatedBytes"`, `json:"actionMode"`)
  - `scanner.ProgressEvent{Completed int, Total int, CurrentPath string, ElapsedMs int64}` (`camelCase` JSON tags)
  - `scanner.Options{Workers int, Timeout time.Duration, Budget time.Duration, IncludeFiles bool, MinFileBytes int64, MaxChildren int, MaxFiles int, HomeDir string}`
  - `scanner.VolumeSnapshot(path string) (scanner.VolumeInfo, error)`
  - `scanner.DefaultMacRoots(homeDir string) []string`
  - `scanner.Overview(ctx context.Context, roots []string, opts Options, onObs func(Observation), onProgress func(ProgressEvent)) ([]Observation, error)`
  - `scanner.InspectRoot(ctx context.Context, root string, opts Options, onObs func(Observation), onProgress func(ProgressEvent)) ([]Observation, error)`
  - `scanner.ScanDumps(ctx context.Context, cfg config.Config, homeDir string, onObs func(Observation)) ([]Observation, error)`

- [ ] **Step 1: Write failing tests for APFS blocks, hard links, symlinks, TCC `EACCES`, cancellation, and `.hprof` scan (Review Focus #1 & #5)**

In `internal/scanner/scanner_test.go`:
```go
func TestInspectRootHardLinksSymlinksAndSparse(t *testing.T) {
	// Temp dir with:
	// - file A (2 MiB) + hard link B -> A: assert A has StatusComplete and allocated bytes > 0,
	//   B has StatusDuplicateHardlink and AllocatedBytes == nil (not double counted).
	// - symlink C -> /etc: assert StatusSkippedSymlink, AllocatedBytes == nil.
	// - subdirectory D with file: assert D measured as Kind=="directory", CanDrill==true.
}

func TestOverviewPermissionDeniedDistinctFromTimeout(t *testing.T) {
	// Skip if running as root (uid == 0).
	// Create chmod 0000 dir inside temp root (restore 0700 in t.Cleanup).
	// Run Overview: assert status == StatusPermissionDenied (NOT StatusComplete, NOT StatusTimeout).
}

func TestOverviewCancellationPreservesCompletedResults(t *testing.T) {
	// Cancel ctx mid-scan and verify partial results already emitted are preserved and unfinished roots get StatusCancelled/StatusNotScanned.
}

func TestScanDumpsFiltersAgeSizeExcludedAndDetectsApp(t *testing.T) {
	// Temp tree with:
	// - old large java_error_in_studio_1.hprof (passes, App == "Android Studio")
	// - small .hprof below MinSizeMB (skipped)
	// - .hprof inside excluded node_modules/ (skipped)
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/scanner`
Expected: FAIL (package undefined).

- [ ] **Step 3: Implement `volume_darwin.go`, `types.go`, and `scanner.go`**

- `VolumeSnapshot`: use `syscall.Statfs(path, &st)` computing `Total = Blocks * uint64(Bsize)`, `Available = Bavail * uint64(Bsize)`, `Used = Total - Bfree*uint64(Bsize)`.
- Directory measurement (`measureDir`): native Go walk using `os.ReadDir` + `os.Lstat` (`syscall.Stat_t`), never following symlinks, skipping entries where `st.Dev != rootDev`, deduplicating hard links (`dev:inode` map) per measurement, summing `st.Blocks * 512`, checking `ctx.Err()` every entry, distinguishing `errors.Is(err, os.ErrPermission)` (`StatusPermissionDenied` if root unreadable, `StatusPartial` with detail if nested unreadable) vs `errors.Is(err, context.DeadlineExceeded)` (`StatusTimeout`) vs `errors.Is(err, context.Canceled)` (`StatusCancelled`).
- `Overview`: worker pool of `opts.Workers` (default 4) reading roots channel, applying per-area `context.WithTimeout` bounded by overall `opts.Budget` (default 30s), streaming each completed `Observation` immediately via `onObs`.
- `InspectRoot`: lists immediate children (up to `MaxChildren`, default 200), prioritizes technical categories first, measures each child, and when `IncludeFiles` is true walks recursively (`xdev`) for files `>= MinFileBytes` (default 100 MiB, up to `MaxFiles`, default 200).
- `ScanDumps`: walks `cfg.ScanFolders` skipping `cfg.ExcludedPatterns`, matching `*.hprof` with size `>= cfg.MinSizeMB` and age `>= cfg.MinAgeDays`, tagging app via `classify.DetectHprofApp`.

- [ ] **Step 4: Run tests with race detector to verify they pass**

Run: `go test -race -v ./internal/scanner`
Expected: PASS (no races).

- [ ] **Step 5: Commit**

```bash
git add internal/scanner
git commit -m "feat: add concurrent streaming scanner with APFS and TCC handling"
```

---

### Task 4: Reversible Quarantine & Audit Log (`internal/quarantine`)

**Files:**
- Create: `internal/quarantine/quarantine.go`
- Create: `internal/quarantine/quarantine_test.go`

**Interfaces:**
- Consumes: `policy.EvaluateForStage`, `classify.Path`
- Produces:
  - Sentinel errors: `quarantine.ErrNotEligible`, `quarantine.ErrDestinationExists`, `quarantine.ErrCrossDevice`, `quarantine.ErrEntryNotFound`, `quarantine.ErrOutsideQuarantine`
  - `quarantine.Entry{ID string, BatchID string, OriginalPath string, QuarantinedPath string, Kind string, Category string, AllocatedBytes int64, StagedAt string, Status string}` (`Status`: `"staged"`, `"restored"`, `"purged"`, `"missing"`; all exported fields use `camelCase` JSON tags for Wails v2 bindings)
  - `quarantine.Manager` constructed via `quarantine.NewManager(stateDir, homeDir string) *Manager`
  - `(m *Manager) Stage(paths []string) ([]Entry, error)`
  - `(m *Manager) List() ([]Entry, error)` (returns active `"staged"` and `"missing"` entries)
  - `(m *Manager) Restore(entryID string) (Entry, error)`
  - `(m *Manager) Purge(entryIDs []string) ([]Entry, error)`

- [ ] **Step 1: Write failing tests for Stage → Restore → Purge, collision guard, corrupted manifest, and purge escape (Review Focus #3 & #4)**

In `internal/quarantine/quarantine_test.go`:
```go
func TestStageRestoreAndPurgeRoundTrip(t *testing.T) {
	// Stage eligible cache dir + .hprof file inside temp home.
	// Assert original paths gone, quarantined files exist, List() returns 2 staged entries,
	// cleanup-YYYY-MM-DD.log has STAGE lines.
	// Restore 1 entry: assert original file content intact, List() now has 1 entry,
	// audit log has RESTORE line.
	// Purge remaining entry: assert quarantined path deleted, List() empty, audit log has PURGE line.
}

func TestStageRefusesProtectedPaths(t *testing.T) {
	// Attempt Stage on repo containing .git and on symlink: assert ErrNotEligible and originals untouched.
}

func TestRestoreRefusesToOverwriteExistingDestination(t *testing.T) {
	// Stage file, recreate a different file at OriginalPath, call Restore:
	// assert errors.Is(err, ErrDestinationExists), both files remain intact.
}

func TestListToleratesCorruptManifestAndMissingFileAndPurgeBlocksEscape(t *testing.T) {
	// Append garbage JSON line to manifest.jsonl + manually delete one quarantined file + craft entry pointing outside QuarantineRoot.
	// Assert List() succeeds without error and marks deleted file as StatusMissing.
	// Assert Purge() on escaped path returns ErrOutsideQuarantine and leaves external target untouched.
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/quarantine`
Expected: FAIL (package undefined).

- [ ] **Step 3: Implement `internal/quarantine/quarantine.go`**

- Store items under `<stateDir>/quarantine/<batch-id>/<entry-id>-<basename>`, manifest in `<stateDir>/quarantine/manifest.jsonl`, audit log in `<stateDir>/cleanup-YYYY-MM-DD.log`.
- `Stage`: mutex-guarded; validate every path with `policy.EvaluateForStage`; compare `stat.Dev` of target and quarantine dir (return `ErrCrossDevice` if different); compute allocated bytes before rename; `os.Rename(src, dst)`; append manifest event + audit log line (`<RFC3339> STAGE <origPath> <bytes> <category>`).
- `List`: fold JSONL events by `ID` (skip malformed lines safely); for `"staged"` entries check `os.Lstat(QuarantinedPath)` and downgrade status to `"missing"` if gone.
- `Restore`: find active `"staged"` entry; verify `os.Lstat(entry.OriginalPath)` returns `os.ErrNotExist` (else `ErrDestinationExists`); `os.MkdirAll(filepath.Dir(entry.OriginalPath), 0o755)`; `os.Rename(entry.QuarantinedPath, entry.OriginalPath)`; append `"restored"` event + `RESTORE` audit line.
- `Purge`: resolve `filepath.Clean` + symlink check on both `QuarantineRoot` and `entry.QuarantinedPath`; require `QuarantinedPath` is strictly a descendant of `QuarantineRoot` (else `ErrOutsideQuarantine`); `os.RemoveAll`; append `"purged"` event + `PURGE` audit line; remove empty batch directory.

- [ ] **Step 4: Run tests with race detector to verify they pass**

Run: `go test -race -v ./internal/quarantine`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/quarantine
git commit -m "feat: add reversible same-volume quarantine with manifest and audit log"
```

---

### Task 5: Wails v2 Scaffold & Go↔Frontend Bridge (`internal/bridge`)

**Files:**
- Create: `wails.json`
- Create: `main.go`
- Create: `internal/bridge/app.go`
- Create: `internal/bridge/app_test.go`
- Modify: `go.mod` (add `github.com/wailsapp/wails/v2`)

**Interfaces:**
- Consumes: `config.Load`, `scanner.*`, `quarantine.Manager`
- Produces:
  - `bridge.Emitter` interface (`Emit(event string, data any)`)
  - `bridge.App` methods bound to Wails:
    - `GetVolumeInfo() (scanner.VolumeInfo, error)`
    - `StartOverview(budgetSeconds int) error`
    - `InspectRoot(root string, includeFiles bool, minFileMiB int, budgetSeconds int) error`
    - `RetryArea(path string, budgetSeconds int) error`
    - `CancelScan()`
    - `ScanDumps() error`
    - `ListQuarantine() ([]quarantine.Entry, error)`
    - `StageToQuarantine(paths []string) ([]quarantine.Entry, error)`
    - `RestoreFromQuarantine(entryID string) (quarantine.Entry, error)`
    - `PurgeQuarantine(entryIDs []string) ([]quarantine.Entry, error)`
    - `RevealInFinder(path string) error` (validates path exists; runs `exec.Command("open", "-R", path)`)
  - Events emitted: `"scan:progress"`, `"scan:observation"`, `"scan:done"`, `"quarantine:updated"`

- [ ] **Step 1: Verify/install Wails v2 CLI and write failing unit tests for `internal/bridge`**

Install Wails v2 CLI if missing (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`) and verify `wails version`.

In `internal/bridge/app_test.go`:
```go
func TestBridgeStartOverviewEmitsEventsAndCancelStopsActiveScan(t *testing.T) {
	// Use fake Emitter recording (event, payload) and temp home roots.
	// Call StartOverview(10), wait for "scan:done", assert >= 1 "scan:observation" emitted.
}

func TestBridgeStageRestorePurgeEmitsQuarantineUpdated(t *testing.T) {
	// Stage eligible temp file via App.StageToQuarantine -> assert "quarantine:updated" emitted with count 1.
	// Restore via App.RestoreFromQuarantine -> assert count 0.
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/bridge`
Expected: FAIL (package undefined).

- [ ] **Step 3: Implement `internal/bridge/app.go`, `wails.json`, and `main.go`**

- `bridge.App`: holds mutex-protected active scan `context.CancelFunc` (cancels any prior scan cleanly before starting a new one), `quarantine.Manager`, `homeDir`, `stateDir`, `configPath`, and `Emitter` (defaults to Wails `runtime.EventsEmit` when `Startup(ctx)` runs).
- `wails.json`: configures `frontend:install` (`pnpm install`), `frontend:build` (`pnpm run build`), `frontend:dev:watcher` (`pnpm run dev`), output binary `heap-sweeper`.
- `main.go`: Wails v2 `wails.Run` with min window size `960x640`, default `1120x700`, macOS titlebar/appearance support, binding `bridge.App`.

- [ ] **Step 4: Run Go tests across all packages**

Run: `go test -race -v ./...`
Expected: PASS across `config`, `classify`, `policy`, `scanner`, `quarantine`, `bridge`.

- [ ] **Step 5: Commit**

```bash
git add go.mod go.sum wails.json main.go internal/bridge
git commit -m "feat: wire Wails v2 app scaffold and streaming Go bridge"
```

---

### Task 6: Sober macOS Frontend UI (`frontend/`)

**Files:**
- Create: `frontend/package.json`, `frontend/tsconfig.json`, `frontend/vite.config.ts`, `frontend/index.html`
- Create: `frontend/src/main.ts`
- Create: `frontend/src/styles/tokens.css`
- Create: `frontend/src/lib/format.ts`
- Create: `frontend/src/lib/format.test.ts`
- Create: `frontend/src/lib/types.ts`
- Create: `frontend/src/components/Topbar.svelte`
- Create: `frontend/src/components/AreaList.svelte`
- Create: `frontend/src/components/Inspector.svelte`
- Create: `frontend/src/components/QuarantineView.svelte`
- Create: `frontend/src/App.svelte`

**Interfaces:**
- Consumes: Wails generated bindings (`frontend/wailsjs/go/bridge/App`) and `EventsOn("scan:progress" | "scan:observation" | "scan:done" | "quarantine:updated")`
- Produces: compiled `frontend/dist/` embedded into `main.go`

- [ ] **Step 1: Initialize Svelte + TypeScript Vite frontend and write failing unit test for formatting helpers**

Create `frontend/package.json` with `svelte`, `@sveltejs/vite-plugin-svelte`, `vite`, `typescript`, `svelte-check`, `vitest`. Install deps with `pnpm install`.

In `frontend/src/lib/format.test.ts`:
```ts
import { describe, it, expect } from "vitest";
import { formatBinaryBytes, shortenHomePath } from "./format";

describe("formatBinaryBytes", () => {
  it("formats null as pending dash and bytes in binary units", () => {
    expect(formatBinaryBytes(null)).toBe("—");
    expect(formatBinaryBytes(1024 * 1024 * 1024)).toBe("1,0 GiB");
    expect(formatBinaryBytes(256 * 1024 * 1024)).toBe("256,0 MiB");
  });
});

describe("shortenHomePath", () => {
  it("replaces home prefix with ~", () => {
    expect(shortenHomePath("/Users/alice/.gradle/caches", "/Users/alice")).toBe("~/.gradle/caches");
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd frontend && pnpm test -- --run`
Expected: FAIL (`./format` missing).

- [ ] **Step 3: Implement `tokens.css`, `format.ts`, `types.ts`, the 4 components, and `App.svelte`**

Follow the approved visual prototype (`heap-sweeper-gui-mockup.html`) and `frontend-design` rules:
- `tokens.css`: exact light/dark macOS token palette via `@media (prefers-color-scheme: dark)` + optional manual toggle; system UI font + monospace `tabular-nums`; hairline `1px` borders; zero neon/gradients/decorative shadows.
- `Topbar.svelte`: volume capacity bar + available GiB, 3-tab segmented control (`Visão Geral`, `Dumps .hprof`, `Quarentena (N · X GiB)`), `Reescanear` / `Parar`.
- `AreaList.svelte`: streams observations live sorted by `reviewPriority` then `allocatedBytes` desc; proportional bar per row; checkboxes rendered **only** when `obs.eligible === true`; drill-down button on directories (`obs.canDrill`) with breadcrumb trail and optional "Arquivos grandes (>= 100 MiB)" toggle; dedicated warning divider for `timeout` (with inline **Retomar (120s)** button) and `permission_denied` (with Full Disk Access hint).
- `Inspector.svelte`: displays full path, allocated vs. logical bytes, honest APFS caveat, and single contextual action (`Mover para Quarentena` if `actionMode === "quarantine"`, `Copiar comando` + `Abrir no Finder` if `actionMode === "guided"`, read-only notice only if `actionMode === "readonly"`).
- `QuarantineView.svelte`: prominent amber banner stating total GiB **still occupying disk** while reversible; per-item **Restaurar** (1 click, surfaces `ErrDestinationExists` clearly); red **Liberar espaço real…** button opening confirmation modal with exact item count, allocated bytes, and APFS/non-Trash notice.
- `App.svelte`: loads volume info + quarantine + triggers `StartOverview(30)` on mount; triggers `ScanDumps()` on demand when switching to `Dumps .hprof` tab; subscribes to Wails streaming events.

- [ ] **Step 4: Run frontend unit tests, typecheck, and production build**

Run: `cd frontend && pnpm test -- --run && pnpm check && pnpm build`
Expected: All tests PASS, 0 `svelte-check` errors, `dist/` built cleanly.

- [ ] **Step 5: Commit**

```bash
git add frontend
git commit -m "feat: implement sober macOS Svelte UI with quarantine flow"
```

---

### Task 7: End-to-End Verification, Legacy Bash Retirement, CI & Docs

**Files:**
- Create: `internal/bridge/lifecycle_test.go`
- Modify: `.gitignore` (ignore `build/bin/`, `frontend/node_modules/`, `frontend/dist/`)
- Modify: `.github/workflows/ci.yml` (replace ShellCheck/Bats with Go `go test -race ./...` + frontend `pnpm test && pnpm check && pnpm build`)
- Modify: `README.md` (rewrite for Go + Wails macOS desktop app)
- Delete: `bin/`, `lib/`, `tests/`, `install.sh`, `uninstall.sh`, `share/`

**Interfaces:**
- Consumes: all prior tasks
- Produces: verified `build/bin/heap-sweeper.app` (unsandboxed macOS build), passing Go + Frontend + E2E lifecycle suites, clean 100%-Go repository.

- [ ] **Step 1: Write end-to-end controlled lifecycle test (`internal/bridge/lifecycle_test.go`)**

Create `internal/bridge/lifecycle_test.go` containing `TestEndToEndControlledLifecycle` covering: scan → drill-down → stage to quarantine → restore (verify bytes identical) → re-stage → purge (verify disk removal + `cleanup-YYYY-MM-DD.log` audit lines).

- [ ] **Step 2: Run full Go + Frontend verification and build macOS `.app`**

Run:
```bash
go test -race -v ./...
cd frontend && pnpm test -- --run && pnpm check && pnpm build
cd .. && wails build
```
Expected: All Go tests PASS (0 races), frontend tests + typecheck + build PASS, `build/bin/heap-sweeper.app` created with exit code 0.

- [ ] **Step 3: Retire legacy Bash files and update `.gitignore`, CI, and `README.md`**

Remove `bin/`, `lib/`, `tests/`, `install.sh`, `uninstall.sh`, `share/` via `git rm -r`. Update `.gitignore`, `.github/workflows/ci.yml` (macOS Go + pnpm workflow), and `README.md` (prerequisites, `wails dev`, `wails build`, 2-stage quarantine safety model, APFS caveats).

- [ ] **Step 4: Re-run full verification on the clean 100%-Go repo**

Run:
```bash
go test -race ./...
cd frontend && pnpm test -- --run && pnpm check && pnpm build
cd .. && wails build
```
Expected: All suites PASS and `build/bin/heap-sweeper.app` builds cleanly with zero leftover Bash references.

- [ ] **Step 5: Commit**

```bash
git add -A
git commit -m "chore: retire legacy Bash CLI and switch repo to 100% Go + Wails"
```

---

## Modo de Execução

:::question
Como você prefere executar este plano após aprová-lo?

São 7 tarefas encadeadas cobrindo política de segurança em filesystem, quarentena reversível, scanner concorrente em Go, UI Wails/Svelte e remoção limpa do legado Bash — onde um erro em `policy` ou `quarantine` custa caro.

- [ ] Subagent-driven — um subagente limpo implementa cada tarefa e um revisor independente valida antes da próxima, com revisão final da branch inteira (mais rigoroso; maior uso de contexto)
- [ ] Native — eu implemento todas as tarefas em sequência nesta mesma sessão e rodo um revisor independente no final (mais rápido e barato)

Recommended: Subagent-driven
:::
