export const enUS = {
  // Topbar
  "topbar.tabsAria": "View modes",
  "topbar.tabOverview": "Overview",
  "topbar.tabDumps": ".hprof Dumps",
  "topbar.tabQuarantine": "Quarantine",
  "topbar.tabHistory": "History",
  "topbar.tabSettings": "Settings",
  "topbar.volumeTooltip": "Main volume: {used} used of {total} ({available} free)",
  "topbar.volumeTooltipFallback": "Main volume capacity",
  "topbar.freeSuffix": "free",
  "topbar.themeToLight": "Switch to light appearance",
  "topbar.themeToDark": "Switch to dark appearance",
  "topbar.themeLight": "Light",
  "topbar.themeDark": "Dark",
  "topbar.stop": "Stop",
  "topbar.rescan": "New scan",

  // ScanHub
  "hub.titleIdle": "Ready to analyze disk space",
  "hub.titleDumps": "Searching JVM heap dumps (.hprof)…",
  "hub.titleMeasuring": "Scanning storage areas ({completed}/{total})",
  "hub.titleStarting": "Starting read-only scan…",
  "hub.subtitleIdle":
    "Scanning is strictly read-only. No files are modified until you choose to move them to reversible quarantine.",
  "hub.subtitleScanning":
    "Collecting configured storage areas and dumps; results open as soon as scanning finishes or if you stop.",
  "hub.startScan": "Start Scan",
  "hub.readOnly": "Read-only",
  "hub.stop": "Stop",
  "hub.volumeLine": "{available} free of {total} on the main volume",
  "hub.defaultSummary": "Default settings · 30s · large file ≥ 100 MiB",
  "hub.groupsSummary": "{count} group(s){extras}",
  "hub.groupsExtras": " + {count} folder(s)",
  "hub.dumpsSummary": ".hprof Dumps",
  "hub.depthShort": "depth {depth}",
  "hub.largeShort": "large ≥ {mib} MiB",
  "hub.configure": "Configure",
  "hub.liveScanningDumps": "Walking configured folders for .hprof dumps…",
  "hub.livePreparing": "Preparing storage area measurements…",
  "hub.areasMeasured": "Areas measured:",
  "hub.dumpsFound": ".hprof dumps:",
  "hub.elapsed": "Elapsed:",

  // AreaList
  "list.dumpsHeading": "JVM Heap Dumps (.hprof)",
  "list.overviewHeading": "Mac Storage Overview",
  "list.overviewCrumb": "Overview",
  "list.largeFilesPrefix": "Large files (>=",
  "list.largeFilesAria": "Minimum size in MiB for large files",
  "list.resumingArea": "Resuming {path} (120s)…",
  "list.measuring": "Measuring {completed}/{total}",
  "list.scanning": "Scanning…",
  "list.filesFound": "{count} file(s) found",
  "list.depthItems": "Depth 1 · {count} item(s)",
  "list.areasDone":
    "{done}/{total} areas completed · occupied space is not additive and does not guarantee recovery",
  "list.showHiddenSmall": "+{count} < {mib} MiB",
  "list.hideSmall": "hide < {mib} MiB",
  "list.ageFilterAria": "Filter by minimum modification age",
  "list.ageAll": "Any age",
  "list.ageDays": "≥ {days}d old",
  "list.allNewerThanAgeTitle": "All {count} item(s) were modified within the last {days} days.",
  "list.allNewerThanAgeSub": "Lower the age filter or clear it to view recently modified areas.",
  "list.clearAgeFilter": "Show any age",
  "list.legendAria": "Understand bar colors and risk tags",
  "list.legendButton": "Colors",
  "list.legendDialogAria": "Meaning of colors and tags",
  "list.legendTitle": "What each color means",
  "list.legendBlueTitle": "Blue · Reversible quarantine",
  "list.legendBlueDesc":
    "Technical caches, .hprof dumps, or eligible files. Safe to stage into Quarantine with 1-click restore.",
  "list.legendRedTitle": "Red · Critical (do not delete)",
  "list.legendRedDesc":
    "Virtual disks (e.g., Docker.raw), system paths, .git, and backups. Manual deletion can destroy data or break apps.",
  "list.legendGrayTitle": "Gray · Protected / Guided",
  "list.legendGrayDesc":
    "Apps, simulators, and personal folders. Read-only here or managed through their native tool.",
  "list.colAllocated": "Allocated",
  "list.colPath": "Area / Path",
  "list.colAction": "Action",
  "list.listboxAria": "Storage areas",
  "list.emptyScanningDumps": "Searching for .hprof files…",
  "list.emptyScanningAreas": "Measuring storage areas…",
  "list.emptyScanningSub": "Results stream in real time as each measurement completes.",
  "list.emptyDumpsTitle": "No .hprof dumps found.",
  "list.emptyDumpsSub": "No files match the folders and filters configured in Settings.",
  "list.emptyFolderTitle": "Folder has no listable items.",
  "list.emptyFolderSub": "Enable “Large files” above or return to Overview.",
  "list.emptyDefaultTitle": "No areas measured yet.",
  "list.emptyDefaultSub": "Click New scan in the top bar to start diagnostics.",
  "list.allBelowMinTitle": "All {count} item(s) are below {mib} MiB.",
  "list.allBelowMinSub": "Adjust the minimum display size in Settings or show all items temporarily.",
  "list.showAll": "Show all ({count})",
  "list.selectAria": "Select {label}",
  "list.tagCritical": "Critical",
  "list.tagCriticalTitle": "Critical area — select row to see why",
  "list.btnOpen": "Open",
  "list.tagDoNotDelete": "Do not delete",
  "list.tagDoNotDeleteTitle": "Do not delete manually — select row to see why",
  "list.tagReversible": "Reversible",
  "list.tagGuided": "Guided",
  "list.tagReadOnly": "Read-only",
  "list.attentionDivider": "Incomplete or blocked ({count}) — not counted as empty",
  "list.attentionPermission":
    "Permission denied (TCC) — grant Full Disk Access in System Settings > Privacy & Security to measure this area.",
  "list.attentionTimeout": "Time limit reached — resume this area alone with a 120s budget.",
  "list.attentionFallback": "Area was incomplete during the scan.",
  "list.btnResuming": "Resuming…",
  "list.btnResume": "Resume (120s)",
  "list.tagFullDiskAccess": "Full Disk Access",
  "list.subPartial": "partial measurement",
  "list.subHardlink": "duplicate hard link",
  "list.subSymlink": "symlink skipped",
  "list.subMount": "other volume skipped",
  "list.reclaimableShort": "{size} freeable",
  "list.reclaimableTitle":
    "Private / immediately reclaimable on APFS (shared blocks from clones or local snapshots excluded)",
  "list.footerEmpty": "Select eligible items to move to reversible Quarantine.",
  "list.footerNote": "APFS · read-only until you act",
  "list.footerSelected": "{count} selected · {size} allocated",
  "list.btnClear": "Clear",
  "list.btnStaging": "Moving…",
  "list.btnStage": "Move to Quarantine",

  // Inspector
  "insp.aria": "Selected area inspector",
  "insp.empty":
    "Select a row to inspect the full path, allocated vs. logical bytes, and the safest action available.",
  "insp.allocatedLabel": "Allocated on disk",
  "insp.allocatedBlocksLabel": "Allocated blocks",
  "insp.privateLabel": "Private / Reclaimable",
  "insp.logicalLabel": "Logical size",
  "insp.logicalLimitLabel": "Logical limit",
  "insp.riskLabel": "Risk",
  "insp.modeLabel": "Mode",
  "insp.modified": "Modified {age}",
  "insp.hardLinks": "{count} hard links",
  "insp.partialMeasure": "Partial measurement (blocked subitems)",
  "insp.safeAlternativeLabel": "Safe alternative:",
  "insp.tccTitle": "Access denied by macOS (TCC).",
  "insp.tccBody":
    "This area was not counted as empty. Grant Full Disk Access in System Settings > Privacy & Security to measure occupied space.",
  "insp.guidanceLabel": "Guidance:",
  "insp.sparseDetail":
    "Sparse file: logical size ({logical}) exceeds allocated blocks ({allocated}). Only allocated blocks consume disk space.",
  "insp.sparseVmDetail":
    "Sparse VM disk: the logical limit ({logical}) is the maximum virtual capacity, while allocated blocks ({allocated}) show real physical SSD usage.",
  "insp.sharedApfsDetail":
    "Shared APFS blocks: {shared} of {allocated} are retained by clones or local snapshots; deleting now would immediately free about {private}.",
  "insp.apfsNote":
    "On APFS, allocated space does not guarantee immediate recovery when deleted (clones, local snapshots, and hard links can retain blocks).",
  "insp.guidedCmdLabel": "Read-only inspection command",
  "insp.guidedCmdsLabel": "Copy-only guided commands",
  "insp.copyCmdAria": "Copy command {command}",
  "insp.btnRetrying": "Resuming area (120s)…",
  "insp.btnRetry": "Resume only this area (120s)",
  "insp.permReadOnlyTitle": "Read-only:",
  "insp.permReadOnlyBody": "no permission to inspect or modify this path.",
  "insp.btnExploreChildren": "Explore child folders",
  "insp.btnStaging": "Moving to Quarantine…",
  "insp.btnStage": "Move to Quarantine",
  "insp.btnReveal": "Reveal in Finder",
  "insp.btnCopyCmd": "Copy command",
  "insp.protectedReadOnlyTitle": "Read-only:",
  "insp.protectedReadOnlyBody":
    "protected by DiskLedger's safety policy. No destructive or quarantine action is allowed here.",

  // QuarantineView
  "quarantine.aria": "Reversible quarantine",
  "quarantine.btnClose": "Close",
  "quarantine.emptyTitle": "Quarantine is empty.",
  "quarantine.emptySub":
    "Items moved from Overview or .hprof Dumps appear here first — reversible in 1 click before freeing real disk space.",
  "quarantine.bannerCount": "{count} item(s) in quarantine",
  "quarantine.bannerOccupying": "{size} still occupying disk space",
  "quarantine.bannerSub":
    "While items stay here, they still occupy disk space and can be restored to their original path in 1 click. Confirm permanent purge to reclaim space.",
  "quarantine.btnFreeSpace": "Free real space…",
  "quarantine.movedAt": "{category} · moved {when}",
  "quarantine.statusMissing": "Missing on disk",
  "quarantine.statusOnDisk": "Still on disk",
  "quarantine.btnRestoring": "Restoring…",
  "quarantine.btnRestore": "Restore",
  "quarantine.modalTitle": "Permanently free real disk space?",
  "quarantine.modalBody":
    "You are about to permanently delete {count} item(s) ({size} allocated) from DiskLedger's quarantine.",
  "quarantine.modalWarn":
    "This permanently removes only items inside DiskLedger's quarantine — your macOS Trash is untouched. Actual reclaimed space depends on APFS clones, hard links, and snapshots.",
  "quarantine.btnCancel": "Cancel",
  "quarantine.btnPurging": "Deleting…",
  "quarantine.btnPurgeConfirm": "Delete permanently",
  "quarantine.snapshotsCalloutTitle": "{count} APFS local snapshot(s) active",
  "quarantine.snapshotsCalloutBody":
    "Local snapshots can keep purged files allocated as purgeable space until macOS rotates or thins them.",
  "quarantine.snapshotsViewBtn": "View Snapshots",

  // APFS Local Snapshots Drawer
  "snapshots.pillLabel": "APFS Snapshots · {count}",
  "snapshots.pillAria": "Toggle APFS local snapshots panel ({count} found)",
  "snapshots.aria": "APFS local snapshots",
  "snapshots.title": "APFS Local Snapshots",
  "snapshots.subtitle":
    "Read-only view of local snapshots that can retain purgeable space after deletion.",
  "snapshots.btnRefresh": "Refresh",
  "snapshots.btnRefreshing": "Refreshing…",
  "snapshots.btnClose": "Close",
  "snapshots.loading": "Checking local snapshots via tmutil…",
  "snapshots.unavailableTmutilTitle": "tmutil is not available",
  "snapshots.unavailableTmutilBody":
    "APFS local snapshot inspection requires macOS tmutil, which could not be found on this system.",
  "snapshots.unavailableQueryTitle": "Could not query local snapshots",
  "snapshots.unavailableQueryBody":
    "tmutil returned an error while listing local snapshots on the checked volumes.",
  "snapshots.emptyTitle": "No local snapshots found",
  "snapshots.emptyBody":
    "No APFS local snapshots are currently retaining purgeable space on the checked volumes.",
  "snapshots.kindTimeMachine": "Time Machine",
  "snapshots.kindSystem": "macOS managed",
  "snapshots.volumeLabel": "Volume {volume}",
  "snapshots.copyDeleteCmd": "Copy command",
  "snapshots.copyDeleteCmdAria": "Copy delete command for {name}",
  "snapshots.thinLabel": "Guided thin command (read-only suggestion — run manually in Terminal)",
  "snapshots.copyThinCmd": "Copy command",
  "snapshots.copyThinCmdAria": "Copy guided thin command",
  "snapshots.checkedAt": "Checked {when}",

  // Export Diagnostic Report
  "export.button": "Export",
  "export.buttonAria": "Export diagnostic report",
  "export.menuAria": "Export format options",
  "export.markdownTitle": "Markdown (.md)",
  "export.markdownDesc": "Human-readable summary with tables and guidance.",
  "export.jsonTitle": "JSON (.json)",
  "export.jsonDesc": "Structured report (v1 schema) with redacted paths.",
  "export.exporting": "Exporting…",
  "export.toastSaved": "Report saved to {path}",
  "export.toastError": "Failed to export report: {error}",

  // SettingsView
  "settings.title": "Scan Settings",
  "settings.subtitlePrefix": "Saved to",
  "settings.subtitleSuffix": "Quarantine safety locks always remain enforced.",
  "settings.sectionGeneral": "Language & Appearance",
  "settings.languageLabel": "Interface language",
  "settings.languageDesc": "Preview applies immediately; click Save settings to persist across launches",
  "settings.languageAuto": "Automatic (system)",
  "settings.languageEnUS": "English (US)",
  "settings.languagePtBR": "Português (Brasil)",
  "settings.sectionWhat": "What to scan",
  "settings.presetDocker": "Containers (Docker, OrbStack, Colima/Lima)",
  "settings.presetDockerDesc":
    "Docker.raw · OrbStack data.img (~8 TB sparse) · ~/OrbStack mount · Colima/Lima diffdisk · guided mode",
  "settings.presetSimulators": "Xcode & CoreSimulator",
  "settings.presetSimulatorsDesc":
    "User/system CoreSimulator & Xcode DerivedData · guided mode",
  "settings.presetAiModels": "Local AI / LLM models & caches",
  "settings.presetAiModelsDesc":
    "Ollama, Hugging Face, LM Studio, and PyTorch/MLX · read-only / guided mode",
  "settings.presetPackageStores": "Modern package stores & caches",
  "settings.presetPackageStoresDesc":
    "uv, pnpm, bun, Cargo (CARGO_HOME + target/), Go (GOCACHE/GOMODCACHE), Playwright & brew · guided mode",
  "settings.presetAgentWorktrees": "Coding agent git worktrees",
  "settings.presetAgentWorktreesDesc":
    "Claude Code, Codex & Cursor worktrees · dirty worktrees strictly read-only",
  "settings.presetApps": "Applications",
  "settings.presetAppsDesc": "/Applications · guided mode",
  "settings.presetBuildCaches": "Build & package caches",
  "settings.presetBuildCachesDesc": "Gradle, npm, Yarn, nvm, and pub-cache",
  "settings.presetUserCaches": "User caches & local tools",
  "settings.presetUserCachesDesc": "~/.cache · ~/Library/Caches · ~/.local",
  "settings.presetPersonal": "Personal folders",
  "settings.presetPersonalDesc": "~/Downloads · ~/Workspace (protected roots; drill down for files)",
  "settings.presetDumps": "Include .hprof dumps in the main scan",
  "settings.presetDumpsDesc": "Automatically populates the .hprof Dumps tab when clicking Start Scan",
  "settings.sectionWhere": "Where to scan & exclusions",
  "settings.customRootsLabel": "Extra folders in Overview",
  "settings.customRootsDesc": "Add directories outside built-in presets (e.g., ~/Movies).",
  "settings.btnAddFolder": "Add folder…",
  "settings.customRootPlaceholder": "~/Movies or /path/to/folder",
  "settings.btnInclude": "Add",
  "settings.removeRootAria": "Remove {path}",
  "settings.excludedLabel": "Excluded patterns",
  "settings.excludedDesc": "Applied to .hprof dump search and recursive large-file scans (comma-separated)",
  "settings.dumpFoldersLabel": "Search folders for .hprof dumps",
  "settings.dumpFoldersDesc": "One folder per line (supports ~/ and $HOME)",
  "settings.sectionLimits": "Scan limits & depth",
  "settings.budgetLabel": "Total scan time budget",
  "settings.budgetDesc": "Maximum time before marking remaining areas as timeout (5–3600s)",
  "settings.timeoutLabel": "Timeout per individual area",
  "settings.timeoutDesc": "Prevents one slow folder from blocking the rest (1–3600s)",
  "settings.depthLabel": "Overview depth",
  "settings.depthDesc": "0 measures only each area root; 1 lists immediate children on the first pass",
  "settings.depth0": "0 — Roots (fastest)",
  "settings.depth1": "1 — Immediate children",
  "settings.maxChildrenLabel": "Max children per folder",
  "settings.maxChildrenDesc": "Limit of entries inspected when exploring a folder (10–2000)",
  "settings.minDisplayLabel": "Minimum size to display in list",
  "settings.minDisplayDesc": "0 MiB shows everything; higher values hide smaller items from the list",
  "settings.sectionLarge": "Large files & .hprof Dumps",
  "settings.largeFileLabel": "Consider “large file” starting at",
  "settings.largeFileDesc": "Default threshold used in recursive large-file inspection",
  "settings.includeLargeLabel": "Search large files by default when opening folders",
  "settings.includeLargeDesc": "Automatically enables the large-file filter during drill-down",
  "settings.dumpMinSizeLabel": "Minimum .hprof dump size",
  "settings.dumpMinSizeDesc": ".hprof files smaller than this value are ignored",
  "settings.dumpMinAgeLabel": "Minimum .hprof dump age",
  "settings.dumpMinAgeDesc": "0 includes recent dumps; default is 7 days",
  "settings.unitDays": "days",
  "settings.appDetectionLabel": "Detect originating application (.hprof)",
  "settings.appDetectionDesc": "Identifies Android Studio, IntelliJ, Gradle, Eclipse, etc.",
  "settings.btnReset": "Restore defaults",
  "settings.btnSaving": "Saving…",
  "settings.btnSave": "Save settings",
  "settings.fallbackTitle": "Could not load settings",
  "settings.fallbackLoading": "Loading preferences…",
  "settings.btnRestoring": "Restoring…",

  // App toasts & dialogs
  "toast.settingsSavedRescan": "Settings saved — click New scan to apply",
  "toast.settingsSaved": "Settings saved",
  "toast.settingsReset": "Settings restored to defaults",
  "toast.selectDirTitle": "Select folder to scan",
  "toast.selectDirError": "Failed to select folder: {error}",
  "toast.scanStartError": "Failed to start scan: {error}",
  "toast.inspectError": "Failed to inspect folder: {error}",
  "toast.dumpsError": "Failed to search dumps: {error}",
  "toast.retryError": "Failed to resume area: {error}",
  "toast.quarantineRefreshed": "Quarantine refreshed",
  "toast.overlapAdjusted": "Overlapping selection adjusted to avoid double counting",
  "toast.stagedCount": "{count} item(s) moved to Quarantine (reversible)",
  "toast.commandCopied": "Command copied to clipboard",
  "toast.commandCopyFailed": "Could not copy command automatically",
  "toast.revealError": "Could not reveal in Finder: {error}",
  "toast.restoredTo": "Restored to {path}",
  "toast.purgedCount": "{count} item(s) permanently deleted · audit log updated",
  "toast.scanEndedError": "Scan ended with error: {error}",
  "toast.scanStopped": "Scan stopped",
  "toast.areaResumed": "Area resumed: {path}",

  // Categories, Risk, ActionMode, Status
  "cat.virtual_disk": "Virtual disk",
  "cat.simulators": "Xcode Simulators",
  "cat.ai_models": "AI / LLM models",
  "cat.developer_tools": "Developer tools",
  "cat.cache_location": "Cache",
  "cat.development_artifacts": "Build artifacts",
  "cat.possible_dump": ".hprof Dump",
  "cat.applications": "Applications",
  "cat.personal_files": "Personal files",
  "cat.backups": "Backups",
  "cat.repository_metadata": "Repository metadata (.git)",
  "cat.system": "System",
  "cat.unknown": "Storage area",

  "risk.high": "High",
  "risk.medium": "Medium",
  "risk.low": "Low",

  "mode.quarantine": "Quarantine",
  "mode.guided": "Guided",
  "mode.readonly": "Read-only",

  "status.timeout": "timeout",
  "status.permission_denied": "no access",
  "status.not_scanned": "not scanned",
  "status.cancelled": "cancelled",
  "status.partial": "partial",
  "status.skipped_symlink": "symlink",
  "status.skipped_mount": "other volume",
  "status.duplicate_hardlink": "hard link",
  "status.complete": "complete",

  // Relative dates
  "time.today": "today",
  "time.oneDayAgo": "1 day ago",
  "time.daysAgo": "{count} days ago",
  "time.justNow": "just now",

  // Quarantine errors
  "qerr.destExists":
    "Could not restore: destination path already exists on disk. Nothing was overwritten and the item remains safe in quarantine.",
  "qerr.crossDevice":
    "Quarantine requires the item to be on the same volume as your home directory. Cross-volume moves are not supported.",
  "qerr.notEligible": "Path is not eligible for quarantine under the safety policy ({raw}).",
  "qerr.notFound": "Item not found in the quarantine manifest.",
  "qerr.outsideRoot": "Blocked operation: path is outside the quarantine directory.",
  "qerr.fallback": "Unexpected error while running quarantine operation.",

  // Critical warnings
  "warn.docker.title": "Docker virtual disk — do not delete manually",
  "warn.docker.reason":
    "Stores the entire Docker Desktop virtual disk image (images, containers, volumes, and internal state). Deleting it manually wipes your entire local Docker environment.",
  "warn.docker.safe":
    "Inspect usage with `docker system df` and clean up via Docker Desktop or copy-only Docker CLI commands (`docker builder prune`, `docker system prune`).",
  "warn.orbstack.title": "OrbStack sparse virtual disk (data.img) — do not delete manually",
  "warn.orbstack.reason":
    "OrbStack uses an APFS sparse virtual disk with a ~8 TB apparent logical limit so it can grow dynamically. Only allocated blocks consume physical SSD space; deleting `data.img` destroys all containers and Linux machines.",
  "warn.orbstack.safe":
    "Compare Logical limit vs. Allocated blocks here, then inspect or prune via `docker system df`, `orb status`, `docker builder prune`, or `docker system prune`.",
  "warn.orbstack_mount.title": "OrbStack virtual filesystem mount (0 B local storage)",
  "warn.orbstack_mount.reason":
    "`~/OrbStack` is a live virtual mount exposing running containers and Linux machines to Finder. It consumes 0 bytes on your Mac SSD and is intentionally not traversed; real usage lives inside OrbStack `data.img`.",
  "warn.orbstack_mount.safe":
    "Inspect actual allocated blocks in `~/Library/Group Containers/HUAQ24HBR6.dev.orbstack` or run `orb status` in Terminal.",
  "warn.colima.title": "Colima / Lima virtual disk (diffdisk) — do not delete manually",
  "warn.colima.reason":
    "Colima and Lima store VM state in sparse `diffdisk` images that grow on demand and do not auto-shrink when files are deleted inside the VM. Deleting `diffdisk` directly corrupts the VM.",
  "warn.colima.safe":
    "Inspect with `colima status` / `limactl list`, prune containers via `docker system prune`, or recreate a lean VM with `colima delete`.",
  "warn.xcode_derived.title": "Xcode DerivedData — read-only guided breakdown",
  "warn.xcode_derived.reason":
    "Stores Xcode build intermediates and search indexes. Direct quarantine is disabled here so active Xcode builds are not disrupted.",
  "warn.xcode_derived.safe":
    "Inspect per-project sizes with `du -sh ~/Library/Developer/Xcode/DerivedData/*` or clear manually in Xcode / Terminal when Xcode is closed.",
  "warn.xcode_simulators.title": "Xcode CoreSimulator — manage via xcrun simctl",
  "warn.xcode_simulators.reason":
    "Contains iOS/watchOS/tvOS simulator devices and runtimes managed by Xcode. Removing files manually can leave broken simulator metadata.",
  "warn.xcode_simulators.safe":
    "Inspect and clean unused devices/runtimes with copy-only `xcrun simctl` commands (e.g., `xcrun simctl delete unavailable`).",
  "warn.bun_cache.title": "Bun package cache — avoid `bun pm cache rm`",
  "warn.bun_cache.reason":
    "Running `bun pm cache rm` or deleting files directly breaks `<cache>/links/` used by Bun global links and workspaces.",
  "warn.bun_cache.safe":
    "Preview with `bun pm cache prune --dry-run` and prune safely by age with `bun pm cache prune --max-age 30`.",
  "warn.worktree_dirty.title": "Dirty git worktree — uncommitted changes protected",
  "warn.worktree_dirty.reason":
    "Read-only `git status --porcelain` detected uncommitted or untracked changes in this coding-agent worktree. Removal commands and quarantine are blocked.",
  "warn.worktree_dirty.safe":
    "Review and commit or stash your changes inside this worktree first.",
  "warn.worktree_unknown.title": "Git worktree status unverified (fail-closed read-only)",
  "warn.worktree_unknown.reason":
    "DiskLedger could not verify whether this git worktree is clean (`git status` unavailable or timed out), so all removal suggestions remain blocked.",
  "warn.worktree_unknown.safe":
    "Check `git status` manually in Terminal before any cleanup.",
  "warn.worktree_clean.title": "Clean coding-agent git worktree",
  "warn.worktree_clean.reason":
    "Verified clean via read-only `git status --porcelain`. Direct quarantine is disabled because worktrees share metadata with the main `.git` repository.",
  "warn.worktree_clean.safe":
    "Review `git worktree list` and copy `git worktree remove` to detach it cleanly via Git.",
  "warn.pkg_store.title": "Modern package store — use native dry-run / prune CLI",
  "warn.pkg_store.reason":
    "Stores managed by uv, pnpm, Cargo, Go, Playwright, or Homebrew rely on internal hardlinks, indexes, or read-only module trees.",
  "warn.pkg_store.safe":
    "Use the copy-only `--dry-run` and native `prune`/`clean` commands below instead of moving files directly.",
  "warn.vm.title": "Virtual disk image — do not delete manually",
  "warn.vm.reason":
    "This file holds the full disk of a virtual machine. Deleting it directly destroys the VM operating system and data.",
  "warn.vm.safe": "Manage or remove the VM through its virtualization manager.",
  "warn.system.title": "Critical macOS area — do not remove",
  "warn.system.reason":
    "Contains essential operating system files or virtual memory (swap/sleepimage). Modifying or deleting them can break macOS.",
  "warn.git.title": "Git history (.git) — do not remove",
  "warn.git.reason":
    "Stores the complete commit history, branches, and local objects of the repository. Removing it corrupts version control for this project.",
  "warn.backups.title": "Protected backup — do not delete manually",
  "warn.backups.reason":
    "Contains backup snapshots or archives. Manual deletion can invalidate previous restore points.",
  "warn.backups.safe": "Adjust retention or remove old snapshots through the backup app itself.",
  "warn.hf_hub.title": "Hugging Face Hub cache — never partially quarantine",
  "warn.hf_hub.reason":
    "Hugging Face stores model weights as content-addressed blobs linked by relative symlinks inside snapshots/. Moving individual subfolders or files into quarantine corrupts the cache layout.",
  "warn.hf_hub.safe":
    "Inspect and dry-run cleanup in Terminal with `hf cache ls` and `hf cache rm --dry-run`.",
  "warn.ollama_override.title": "Ollama directory override detected (launchctl setenv)",
  "warn.ollama_override.reason":
    "Ollama GUI on macOS reads OLLAMA_MODELS from launchd (`launchctl setenv OLLAMA_MODELS <dir>`), not from shell rc files. Confirm with `launchctl getenv OLLAMA_MODELS` so Terminal `ollama rm` targets the same folder.",
  "warn.ollama_override.safe":
    "Inspect models with `ollama list` and remove manually with `ollama rm <model>`.",
  "warn.ollama_gui.title": "macOS Ollama GUI note (launchctl setenv)",
  "warn.ollama_gui.reason":
    "If Ollama GUI uses a custom models directory on macOS, it applies that override via `launchctl setenv OLLAMA_MODELS <dir>`. Check the active directory before deleting models.",
  "warn.ollama_gui.safe":
    "Inspect models with `ollama list` and remove manually with `ollama rm <model>`.",

  // Backend classify HintKeys
  "hint.ai_ollama":
    "Inspect Ollama models with ollama list / ollama rm; check launchctl setenv OLLAMA_MODELS if Ollama GUI uses a custom directory",
  "hint.ai_ollama_override":
    "Custom OLLAMA_MODELS directory detected; check launchctl setenv OLLAMA_MODELS for Ollama GUI and manage models with ollama rm",
  "hint.ai_huggingface":
    "Inspect Hugging Face / MLX cache with hf cache ls; never partially quarantine inside hub (breaks blobs/symlinks)",
  "hint.ai_lmstudio": "Inspect local models in LM Studio (read-only)",
  "hint.ai_pytorch":
    "Inspect local PyTorch/MLX caches (read-only; MLX models also share Hugging Face Hub)",
  "hint.gradle_wrapper": "Review downloaded Gradle versions",
  "hint.gradle_caches": "Inspect build and dependency caches",
  "hint.npm_npx": "Review npx package installs",
  "hint.npm_cacache": "Inspect npm package cache",
  "hint.yarn": "Inspect Yarn packages and versions",
  "hint.nvm": "Review installed Node versions",
  "hint.pub_cache": "Inspect Dart packages",
  "hint.dart_server": "Inspect Dart analysis data",
  "hint.local_tools": "Inspect local tools and environments",
  "hint.docker_disk":
    "Inspect Docker images and build cache with docker system df; never delete Docker.raw manually",
  "hint.orbstack_disk":
    "OrbStack sparse virtual disk (data.img): apparent ~8 TB logical limit is not physical usage; inspect allocated blocks",
  "hint.orbstack_mount":
    "~/OrbStack is a 0-byte virtual mount (not local disk usage); actual usage lives in OrbStack data.img",
  "hint.colima_disk":
    "Colima/Lima VM disk (diffdisk): sparse images do not auto-shrink; prune inside the VM or recreate via colima delete",
  "hint.lima_disk":
    "Lima VM virtual disk (diffdisk): manage or delete the VM via limactl instead of removing disk files directly",
  "hint.virtual_disk": "Review images/cache in Docker",
  "hint.simulators": "Review unavailable Xcode simulator devices via xcrun simctl",
  "hint.simulators_runtimes": "Review unused Xcode simulator runtimes via xcrun simctl",
  "hint.xcode_derived_data":
    "Xcode DerivedData build cache; inspect project sizes or clean via copy-only command",
  "hint.pkg_uv": "uv Python package cache: inspect size and prune unreferenced entries with uv cache prune",
  "hint.pkg_pnpm":
    "pnpm global content-addressable store: prune unreferenced packages safely with pnpm store prune",
  "hint.pkg_bun":
    "Bun package cache: use bun pm cache prune --dry-run / --max-age; avoid bun pm cache rm (breaks <cache>/links/)",
  "hint.pkg_cargo": "Rust Cargo cache (CARGO_HOME): inspect registry/git cache sizes before cleaning",
  "hint.pkg_cargo_target":
    "Rust Cargo build target/ directory: preview reclaimable artifacts with cargo clean --dry-run",
  "hint.pkg_go_cache": "Go build cache (GOCACHE): preview cleanup with go clean -n -cache",
  "hint.pkg_go_modcache":
    "Go module cache (GOMODCACHE): read-only module tree; preview with go clean -n -modcache",
  "hint.pkg_playwright":
    "Playwright browser cache (ms-playwright): inspect installed browser revisions before removing",
  "hint.pkg_homebrew":
    "Homebrew download cache: preview removable downloads with brew cleanup --dry-run",
  "hint.worktree_clean":
    "Clean git worktree (verified via git status); inspect and remove via copy-only git worktree remove",
  "hint.worktree_dirty":
    "Dirty git worktree with uncommitted changes — protected read-only; never remove before committing or stashing",
  "hint.worktree_unknown":
    "Git worktree status could not be verified — protected read-only (fail-closed)",
  "hint.cache_artifacts": "Inspect cached packages and builds",
  "hint.developer_tools": "Review SDKs and build artifacts",
  "hint.applications": "Review apps you no longer use",
  "hint.personal_files": "Review before archiving off-volume",
  "hint.possible_dump": "Check whether debugging still needs it",
  "hint.backups": "Review retention in the backup app",
  "hint.keep_protected": "Keep; not a cleanup candidate",
  "hint.open_area": "Open this area to identify its contents",

  // History / Scan Diff
  "history.aria": "Local scan history and before-vs-after comparison",
  "history.title": "Scan History & Diff",
  "history.subtitle":
    "Last {max} completed scans saved locally in redacted JSON v1 (no cloud, no background daemon).",
  "history.btnRefresh": "Refresh",
  "history.btnClose": "Close",
  "history.emptyTitle": "No saved scans yet.",
  "history.emptySub":
    "Run a full scan to save your first baseline locally. After cleaning via Quarantine or guided commands, run another scan to confirm reclaimed space.",
  "history.btnStartScan": "Start first scan",
  "history.singleTitle": "1 scan saved — run one more to compare.",
  "history.singleSub":
    "After moving items to Quarantine or running guided commands, start a new scan to see which folders grew or shrank.",
  "history.singleMeta": "Saved {when} · {free} free · {count} area(s)",
  "history.btnNewScan": "Run new scan",
  "history.beforeLabel": "Before",
  "history.afterLabel": "After",
  "history.optionLabel": "{when} · {free} free · {count} items",
  "history.sameScanWarn": "Select two different scans to compare space changes.",
  "history.loading": "Comparing snapshots…",
  "history.cardVolumeFree": "Volume free space Δ",
  "history.cardVolumeSub": "{before} → {after}",
  "history.cardMeasured": "Measured areas Δ",
  "history.cardMeasuredSub": "{before} → {after}",
  "history.cardQuarantine": "Quarantine Δ",
  "history.cardQuarantineSub": "{before} → {after}",
  "history.filterAria": "Filter diff items by change type",
  "history.filterChanged": "Changed ({count})",
  "history.filterShrank": "Shrank ({count})",
  "history.filterGrew": "Grew ({count})",
  "history.filterAddedRemoved": "Added / Removed ({count})",
  "history.filterAll": "All ({count})",
  "history.colPath": "Path",
  "history.colBefore": "Before",
  "history.colAfter": "After",
  "history.colDelta": "Delta",
  "history.noDiffItems": "No size differences detected between these two scans.",
  "history.noFilterMatches": "No items match this filter.",
  "history.statusShrank": "shrank",
  "history.statusGrew": "grew",
  "history.statusAdded": "added",
  "history.statusRemoved": "removed",
  "history.statusUnchanged": "unchanged",
  "history.statusUnmeasured": "unmeasured",
  "history.sourceDumps": ".hprof dump"
} as const;

export type MessageKey = keyof typeof enUS;
