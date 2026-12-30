<script lang="ts">
  import { onMount } from "svelte";
  import {
    CancelScan,
    CompareScans,
    ExportDiagnosticReport,
    GetSettings,
    GetVolumeInfo,
    InspectRoot,
    ListLocalSnapshots,
    ListQuarantine,
    ListScanHistory,
    PurgeQuarantine,
    ResetSettings,
    RestoreFromQuarantine,
    RetryArea,
    RevealInFinder,
    SaveSettings,
    ScanDumps,
    SelectDirectory,
    StageToQuarantine,
    StartFullScan
  } from "../wailsjs/go/bridge/App";
  import { config as wailsConfig, report as wailsReport } from "../wailsjs/go/models";
  import { ClipboardSetText, EventsOn } from "../wailsjs/runtime/runtime";
  import AreaList from "./components/AreaList.svelte";
  import HistoryView from "./components/HistoryView.svelte";
  import Inspector from "./components/Inspector.svelte";
  import QuarantineView from "./components/QuarantineView.svelte";
  import ScanHub from "./components/ScanHub.svelte";
  import SettingsView from "./components/SettingsView.svelte";
  import SnapshotsDrawer from "./components/SnapshotsDrawer.svelte";
  import Topbar from "./components/Topbar.svelte";
  import {
    formatQuarantineError,
    inferHomeDirFromObservation,
    pruneOverlappingPaths,
    shortenHomePath,
    toggleNonOverlappingPath,
    upsertAndSortObservations
  } from "./lib/format";
  import {
    createRetryOrigin,
    resolveRetryObservationTarget,
    shouldCancelOnNavigateOverview,
    type RetryOrigin
  } from "./lib/scanState";
  import { pickDefaultComparison } from "./lib/historyDiff";
  import { resolveLocale, translate, type MessageKey } from "./lib/i18n";
  import type {
    ActiveTab,
    HistoryEntry,
    LanguagePreference,
    Locale,
    Observation,
    ProgressEvent,
    QuarantineEntry,
    ReportFormat,
    ScanDiff,
    ScanDoneEvent,
    ScanMode,
    Settings,
    SnapshotReport,
    ThemeMode,
    VolumeInfo
  } from "./lib/types";

  const DEFAULT_INSPECT_BUDGET = 30;

  let activeTab = $state<ActiveTab>("overview");
  let volumeInfo = $state<VolumeInfo | null>(null);
  let homeDir = $state("");
  let settings = $state<Settings | null>(null);
  let savingSettings = $state(false);
  let settingsError = $state<string | null>(null);

  let hasScanned = $state(false);
  let overviewObservations = $state<Observation[]>([]);
  let inspectObservations = $state<Observation[]>([]);
  let dumpsObservations = $state<Observation[]>([]);
  let dumpsScannedOnce = $state(false);

  let drillStack = $state<string[]>([]);
  let includeLargeFiles = $state(false);
  let minFileMiB = $state(100);

  let selectedPath = $state<string | null>(null);
  let checkedPaths = $state<Set<string>>(new Set());

  let activeScanMode = $state<ScanMode | null>(null);
  let activeScanRoot = $state("");
  let isScanning = $state(false);
  let inFlightScans = $state(0);
  let userCancelled = $state(false);
  let progress = $state<ProgressEvent | null>(null);
  let retryingPath = $state<string | null>(null);
  let retryOrigin = $state<RetryOrigin | null>(null);

  let quarantineEntries = $state<QuarantineEntry[]>([]);
  let stagingBusy = $state(false);
  let busyRestoreId = $state<string | null>(null);
  let purging = $state(false);
  let quarantineError = $state<string | null>(null);

  let snapshotsReport = $state<SnapshotReport | null>(null);
  let snapshotsLoading = $state(false);
  let snapshotsDrawerOpen = $state(false);
  let snapshotsReqId = 0;

  let historyEntries = $state<HistoryEntry[]>([]);
  let historyBeforeId = $state("");
  let historyAfterId = $state("");
  let scanDiff = $state<ScanDiff | null>(null);
  let historyLoading = $state(false);
  let historyError = $state<string | null>(null);
  let diffReqId = 0;

  let exportingReport = $state(false);

  let toastMessage = $state<string | null>(null);
  let toastTimer: ReturnType<typeof setTimeout> | null = null;

  let themeOverride = $state<ThemeMode | null>(null);
  let systemPrefersDark = $state(false);
  let previewLanguage = $state<LanguagePreference | null>(null);

  let resolvedTheme = $derived<ThemeMode>(
    themeOverride ?? (systemPrefersDark ? "dark" : "light")
  );

  let resolvedLocale = $derived<Locale>(
    resolveLocale(previewLanguage ?? settings?.language ?? "auto")
  );

  const t = (key: MessageKey, params?: Record<string, string | number>) =>
    translate(resolvedLocale, key, params);

  $effect(() => {
    if (typeof document !== "undefined") {
      document.documentElement.lang = resolvedLocale;
    }
  });

  let visibleObservations = $derived.by(() => {
    if (activeTab === "dumps") return dumpsObservations;
    if (drillStack.length > 0) return inspectObservations;
    return overviewObservations;
  });

  let selectedObservation = $derived.by(() => {
    if (!selectedPath) return null;
    return visibleObservations.find((obs) => obs.path === selectedPath) ?? null;
  });

  let stagedQuarantineBytes = $derived(
    quarantineEntries
      .filter((entry) => entry.status === "staged")
      .reduce((sum, entry) => sum + (entry.allocatedBytes || 0), 0)
  );

  let snapshotCount = $derived(
    snapshotsReport?.available ? snapshotsReport.snapshots.length : 0
  );

  let canExport = $derived(
    hasScanned && (overviewObservations.length > 0 || dumpsObservations.length > 0)
  );

  function showToast(msg: string) {
    toastMessage = msg;
    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(() => {
      toastMessage = null;
      toastTimer = null;
    }, 2800);
  }

  function applyTheme(override: ThemeMode | null) {
    const root = document.documentElement;
    if (override) {
      root.setAttribute("data-theme", override);
    } else {
      root.removeAttribute("data-theme");
    }
  }

  function toggleTheme() {
    const next: ThemeMode = resolvedTheme === "dark" ? "light" : "dark";
    themeOverride = next;
    applyTheme(next);
  }

  async function refreshVolumeInfo() {
    try {
      const info = await GetVolumeInfo();
      volumeInfo = info;
      if (!homeDir && info?.path && info.path !== "/") {
        homeDir = info.path;
      }
    } catch {
      // Keep previous volume info if query fails transiently.
    }
  }

  async function refreshQuarantine() {
    try {
      const list = await ListQuarantine();
      quarantineEntries = Array.isArray(list) ? list : [];
    } catch (err) {
      quarantineError = formatQuarantineError(err, resolvedLocale);
    }
  }

  function applyHistoryEntries(entries: HistoryEntry[]) {
    const previousLatestId = historyEntries[0]?.id ?? "";
    historyEntries = entries;
    const picked = pickDefaultComparison(
      entries,
      historyBeforeId,
      historyAfterId,
      previousLatestId
    );
    historyBeforeId = picked.beforeId;
    historyAfterId = picked.afterId;
    if (entries.length < 2) {
      scanDiff = null;
    }
  }

  async function loadScanDiff(beforeId: string, afterId: string) {
    if (!beforeId || !afterId || beforeId === afterId) {
      scanDiff = null;
      return;
    }
    const reqId = ++diffReqId;
    historyLoading = true;
    historyError = null;
    try {
      const result = await CompareScans(beforeId, afterId);
      if (reqId !== diffReqId) return;
      scanDiff = (result as unknown as ScanDiff) ?? null;
    } catch (err) {
      if (reqId !== diffReqId) return;
      scanDiff = null;
      historyError = err instanceof Error ? err.message : String(err);
    } finally {
      if (reqId === diffReqId) {
        historyLoading = false;
      }
    }
  }

  async function refreshHistory() {
    historyLoading = true;
    historyError = null;
    try {
      const list = await ListScanHistory();
      const entries = Array.isArray(list) ? (list as unknown as HistoryEntry[]) : [];
      applyHistoryEntries(entries);
      if (activeTab === "history" && historyBeforeId && historyAfterId && historyBeforeId !== historyAfterId) {
        await loadScanDiff(historyBeforeId, historyAfterId);
      }
    } catch (err) {
      historyError = err instanceof Error ? err.message : String(err);
    } finally {
      historyLoading = false;
    }
  }

  function handleSelectHistoryBefore(id: string) {
    historyBeforeId = id;
    void loadScanDiff(id, historyAfterId);
  }

  function handleSelectHistoryAfter(id: string) {
    historyAfterId = id;
    void loadScanDiff(historyBeforeId, id);
  }

  function handleStartScanFromHistory() {
    activeTab = "overview";
    void startFullScan();
  }

  async function refreshSnapshots() {
    const reqId = ++snapshotsReqId;
    snapshotsLoading = true;
    try {
      const raw = await ListLocalSnapshots();
      if (reqId !== snapshotsReqId) return;
      snapshotsReport = {
        available: Boolean(raw?.available),
        unavailableReason: raw?.unavailableReason,
        detail: raw?.detail,
        snapshots: Array.isArray(raw?.snapshots) ? (raw.snapshots as SnapshotReport["snapshots"]) : [],
        guidedThinCommand: raw?.guidedThinCommand ?? "",
        checkedAtUnix: raw?.checkedAtUnix ?? 0
      };
    } catch (err) {
      if (reqId !== snapshotsReqId) return;
      snapshotsReport = {
        available: false,
        unavailableReason: "query_failed",
        detail: err instanceof Error ? err.message : String(err),
        snapshots: [],
        guidedThinCommand: "",
        checkedAtUnix: Math.floor(Date.now() / 1000)
      };
    } finally {
      if (reqId === snapshotsReqId) {
        snapshotsLoading = false;
      }
    }
  }

  function handleToggleSnapshots() {
    snapshotsDrawerOpen = !snapshotsDrawerOpen;
  }

  function handleOpenSnapshotsFromQuarantine() {
    activeTab = "overview";
    snapshotsDrawerOpen = true;
    const list = drillStack.length > 0 ? inspectObservations : overviewObservations;
    if (!selectedPath || !list.some((obs) => obs.path === selectedPath)) {
      selectedPath = list[0]?.path ?? null;
    }
  }

  async function handleExportReport(format: ReportFormat) {
    if (exportingReport || isScanning || !canExport) return;
    exportingReport = true;
    try {
      const payload = {
        format,
        locale: resolvedLocale,
        volume: volumeInfo ?? {
          path: homeDir || "/",
          totalBytes: 0,
          usedBytes: 0,
          availableBytes: 0
        },
        overview: overviewObservations,
        dumps: dumpsObservations,
        drillPath: drillStack.length > 0 ? drillStack[drillStack.length - 1] : "",
        drillItems: drillStack.length > 0 ? inspectObservations : [],
        snapshots: snapshotsReport ?? {
          available: false,
          unavailableReason: "",
          snapshots: [],
          guidedThinCommand: "",
          checkedAtUnix: 0
        },
        quarantineCount: quarantineEntries.filter((entry) => entry.status === "staged").length,
        quarantineBytes: stagedQuarantineBytes
      };
      const result = await ExportDiagnosticReport(wailsReport.ExportRequest.createFrom(payload));
      if (result?.cancelled) {
        return;
      }
      if (result?.saved) {
        showToast(t("export.toastSaved", { path: result.displayPath || result.path || "" }));
      }
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      showToast(t("export.toastError", { error: msg }));
    } finally {
      exportingReport = false;
    }
  }

  async function loadSettings() {
    try {
      const loaded = await GetSettings();
      if (loaded) {
        settings = loaded as unknown as Settings;
        includeLargeFiles = loaded.includeLargeFilesByDefault;
        minFileMiB = loaded.largeFileMiB || 100;
      }
    } catch (err) {
      settingsError = err instanceof Error ? err.message : String(err);
    }
  }

  async function handleSaveSettings(next: Settings) {
    savingSettings = true;
    settingsError = null;
    try {
      const saved = await SaveSettings(wailsConfig.Settings.createFrom(next));
      settings = saved as unknown as Settings;
      previewLanguage = null;
      includeLargeFiles = saved.includeLargeFilesByDefault;
      minFileMiB = saved.largeFileMiB || 100;
      const savedLocale = resolveLocale(saved.language);
      showToast(
        translate(
          savedLocale,
          hasScanned ? "toast.settingsSavedRescan" : "toast.settingsSaved"
        )
      );
      activeTab = "overview";
    } catch (err) {
      settingsError = err instanceof Error ? err.message : String(err);
    } finally {
      savingSettings = false;
    }
  }

  async function handleResetSettings() {
    savingSettings = true;
    settingsError = null;
    try {
      const reset = await ResetSettings();
      settings = reset as unknown as Settings;
      previewLanguage = null;
      includeLargeFiles = reset.includeLargeFilesByDefault;
      minFileMiB = reset.largeFileMiB || 100;
      showToast(translate(resolveLocale(reset.language), "toast.settingsReset"));
    } catch (err) {
      settingsError = err instanceof Error ? err.message : String(err);
    } finally {
      savingSettings = false;
    }
  }

  async function handleSelectDirectory(): Promise<string> {
    try {
      const chosen = await SelectDirectory(t("toast.selectDirTitle"));
      return chosen ?? "";
    } catch (err) {
      showToast(
        t("toast.selectDirError", { error: err instanceof Error ? err.message : String(err) })
      );
      return "";
    }
  }

  async function startFullScan() {
    const prevMode = activeScanMode;
    const prevRoot = activeScanRoot;
    const prevRetryingPath = retryingPath;
    const prevRetryOrigin = retryOrigin;
    const prevActiveTab = activeTab;
    const prevDrillStack = drillStack;
    const prevCheckedPaths = checkedPaths;
    const prevSelectedPath = selectedPath;
    const prevOverviewObservations = overviewObservations;
    const prevDumpsObservations = dumpsObservations;
    const prevDumpsScannedOnce = dumpsScannedOnce;
    const prevProgress = progress;
    activeTab = "overview";
    drillStack = [];
    checkedPaths = new Set();
    selectedPath = null;
    overviewObservations = [];
    dumpsObservations = [];
    dumpsScannedOnce = settings?.presets.hprofDumps ?? true;
    progress = {
      completed: 0,
      total: 0,
      currentPath: "",
      elapsedMs: 0,
      phase: "overview",
      percent: 2
    };
    retryingPath = null;
    retryOrigin = null;
    userCancelled = false;
    activeScanMode = "full";
    activeScanRoot = "";
    inFlightScans += 1;
    isScanning = true;
    try {
      await StartFullScan();
    } catch (err) {
      activeTab = prevActiveTab;
      drillStack = prevDrillStack;
      checkedPaths = prevCheckedPaths;
      selectedPath = prevSelectedPath;
      overviewObservations = prevOverviewObservations;
      dumpsObservations = prevDumpsObservations;
      dumpsScannedOnce = prevDumpsScannedOnce;
      progress = prevProgress;
      inFlightScans = Math.max(0, inFlightScans - 1);
      if (inFlightScans === 0) {
        isScanning = false;
        activeScanMode = null;
        activeScanRoot = "";
        retryingPath = null;
        retryOrigin = null;
      } else {
        activeScanMode = prevMode;
        activeScanRoot = prevRoot;
        retryingPath = prevRetryingPath;
        retryOrigin = prevRetryOrigin;
      }
      showToast(
        t("toast.scanStartError", { error: err instanceof Error ? err.message : String(err) })
      );
    }
  }

  async function startInspectScan(rootPath: string, nextDrillStack?: string[]) {
    const prevMode = activeScanMode;
    const prevRoot = activeScanRoot;
    const prevRetryingPath = retryingPath;
    const prevRetryOrigin = retryOrigin;
    const prevDrillStack = drillStack;
    const prevInspectObservations = inspectObservations;
    const prevSelectedPath = selectedPath;
    const prevCheckedPaths = checkedPaths;
    if (nextDrillStack) {
      drillStack = nextDrillStack;
    }
    checkedPaths = new Set();
    selectedPath = null;
    inspectObservations = [];
    progress = null;
    retryingPath = null;
    retryOrigin = null;
    userCancelled = false;
    activeScanMode = "inspect";
    activeScanRoot = rootPath;
    inFlightScans += 1;
    isScanning = true;
    try {
      await InspectRoot(
        rootPath,
        includeLargeFiles,
        minFileMiB,
        settings?.budgetSeconds || DEFAULT_INSPECT_BUDGET
      );
    } catch (err) {
      drillStack = prevDrillStack;
      inspectObservations = prevInspectObservations;
      selectedPath = prevSelectedPath;
      checkedPaths = prevCheckedPaths;
      inFlightScans = Math.max(0, inFlightScans - 1);
      if (inFlightScans === 0) {
        isScanning = false;
        activeScanMode = null;
        activeScanRoot = "";
        retryingPath = null;
        retryOrigin = null;
      } else {
        activeScanMode = prevMode;
        activeScanRoot = prevRoot;
        retryingPath = prevRetryingPath;
        retryOrigin = prevRetryOrigin;
      }
      showToast(
        t("toast.inspectError", { error: err instanceof Error ? err.message : String(err) })
      );
    }
  }

  async function startDumpsScan() {
    const prevMode = activeScanMode;
    const prevRoot = activeScanRoot;
    const prevRetryingPath = retryingPath;
    const prevRetryOrigin = retryOrigin;
    checkedPaths = new Set();
    selectedPath = null;
    dumpsObservations = [];
    dumpsScannedOnce = true;
    progress = null;
    retryingPath = null;
    retryOrigin = null;
    userCancelled = false;
    activeScanMode = "dumps";
    activeScanRoot = "";
    inFlightScans += 1;
    isScanning = true;
    try {
      await ScanDumps();
    } catch (err) {
      inFlightScans = Math.max(0, inFlightScans - 1);
      if (inFlightScans === 0) {
        isScanning = false;
        activeScanMode = null;
        activeScanRoot = "";
        retryingPath = null;
        retryOrigin = null;
      } else {
        activeScanMode = prevMode;
        activeScanRoot = prevRoot;
        retryingPath = prevRetryingPath;
        retryOrigin = prevRetryOrigin;
      }
      showToast(
        t("toast.dumpsError", { error: err instanceof Error ? err.message : String(err) })
      );
    }
  }

  async function handleRetryArea(path: string, budgetSeconds: number) {
    const prevMode = activeScanMode;
    const prevRoot = activeScanRoot;
    const prevRetryingPath = retryingPath;
    const prevRetryOrigin = retryOrigin;
    retryingPath = path;
    retryOrigin = createRetryOrigin(drillStack);
    progress = null;
    userCancelled = false;
    activeScanMode = "retry";
    activeScanRoot = path;
    inFlightScans += 1;
    isScanning = true;
    try {
      await RetryArea(path, budgetSeconds);
    } catch (err) {
      inFlightScans = Math.max(0, inFlightScans - 1);
      if (inFlightScans === 0) {
        isScanning = false;
        activeScanMode = null;
        activeScanRoot = "";
        retryingPath = null;
        retryOrigin = null;
      } else {
        activeScanMode = prevMode;
        activeScanRoot = prevRoot;
        retryingPath = prevRetryingPath;
        retryOrigin = prevRetryOrigin;
      }
      showToast(
        t("toast.retryError", { error: err instanceof Error ? err.message : String(err) })
      );
    }
  }

  async function handleCancelScan(silent = false) {
    userCancelled = silent !== true;
    try {
      await CancelScan();
    } catch {
      userCancelled = false;
    }
  }

  function handleSelectTab(tab: ActiveTab) {
    if (tab === activeTab) return;
    if (activeTab === "settings" && tab !== "settings") {
      // Revert unsaved language preview when navigating away from Settings.
      previewLanguage = null;
    }
    activeTab = tab;
    checkedPaths = new Set();

    if (tab === "dumps") {
      if (!isScanning && hasScanned && !dumpsScannedOnce) {
        void startDumpsScan();
      } else {
        selectedPath = dumpsObservations[0]?.path ?? null;
      }
    } else if (tab === "overview") {
      const list = drillStack.length > 0 ? inspectObservations : overviewObservations;
      selectedPath = list[0]?.path ?? null;
    } else if (tab === "quarantine") {
      void refreshQuarantine();
    } else if (tab === "history") {
      void refreshHistory();
    } else if (tab === "settings") {
      settingsError = null;
      if (!settings) void loadSettings();
    }
  }

  function handleRescan() {
    void refreshVolumeInfo();
    if (activeTab === "quarantine") {
      void refreshQuarantine();
      showToast(t("toast.quarantineRefreshed"));
      return;
    }
    if (activeTab === "history") {
      activeTab = "overview";
      void startFullScan();
      return;
    }
    if (activeTab === "dumps") {
      void startDumpsScan();
      return;
    }
    if (drillStack.length > 0) {
      void startInspectScan(drillStack[drillStack.length - 1]);
    } else {
      void startFullScan();
    }
  }

  function handleDrill(path: string) {
    const nextStack =
      drillStack[drillStack.length - 1] !== path ? [...drillStack, path] : drillStack;
    void startInspectScan(path, nextStack);
  }

  async function handleNavigateBreadcrumb(index: number | null) {
    if (index === null) {
      if (shouldCancelOnNavigateOverview(isScanning, activeScanMode)) {
        await handleCancelScan(true);
      }
      drillStack = [];
      checkedPaths = new Set();
      selectedPath = overviewObservations[0]?.path ?? null;
      return;
    }
    const target = drillStack[index];
    if (!target) return;
    void startInspectScan(target, drillStack.slice(0, index + 1));
  }

  function handleToggleLargeFiles(enabled: boolean) {
    includeLargeFiles = enabled;
    if (drillStack.length > 0) {
      void startInspectScan(drillStack[drillStack.length - 1]);
    }
  }

  function handleChangeMinFileMiB(mib: number) {
    minFileMiB = mib;
    if (includeLargeFiles && drillStack.length > 0) {
      void startInspectScan(drillStack[drillStack.length - 1]);
    }
  }

  function handleSelectObservation(obs: Observation) {
    selectedPath = obs.path;
  }

  function handleToggleCheck(path: string, checked: boolean) {
    const { next, deselected } = toggleNonOverlappingPath(checkedPaths, path, checked);
    checkedPaths = next;
    if (deselected.length > 0) {
      showToast(t("toast.overlapAdjusted"));
    }
  }

  function handleClearChecks() {
    checkedPaths = new Set();
  }

  async function handleStagePaths(paths: string[]) {
    if (paths.length === 0 || stagingBusy) return;
    stagingBusy = true;
    quarantineError = null;
    try {
      const staged = await StageToQuarantine(paths);
      const stagedSet = new Set(staged.map((entry) => entry.originalPath));
      if (stagedSet.size > 0) {
        overviewObservations = overviewObservations.filter((obs) => !stagedSet.has(obs.path));
        inspectObservations = inspectObservations.filter((obs) => !stagedSet.has(obs.path));
        dumpsObservations = dumpsObservations.filter((obs) => !stagedSet.has(obs.path));

        checkedPaths = new Set([...checkedPaths].filter((p) => !stagedSet.has(p)));

        if (selectedPath && stagedSet.has(selectedPath)) {
          selectedPath = visibleObservations[0]?.path ?? null;
        }
        showToast(t("toast.stagedCount", { count: staged.length }));
        await refreshQuarantine();
      }
    } catch (err) {
      showToast(formatQuarantineError(err, resolvedLocale));
    } finally {
      stagingBusy = false;
    }
  }

  function handleBulkStage(visibleCheckedPaths: string[]) {
    const paths = pruneOverlappingPaths(visibleCheckedPaths);
    void handleStagePaths(paths);
  }

  async function handleCopyCommand(command: string) {
    if (!command) return;
    try {
      const ok = await ClipboardSetText(command);
      if (ok) {
        showToast(t("toast.commandCopied"));
        return;
      }
    } catch {
      // Fallback to browser clipboard API if Wails runtime clipboard is unavailable.
    }
    try {
      await navigator.clipboard.writeText(command);
      showToast(t("toast.commandCopied"));
    } catch {
      showToast(t("toast.commandCopyFailed"));
    }
  }

  async function handleRevealInFinder(path: string) {
    try {
      await RevealInFinder(path);
    } catch (err) {
      showToast(
        t("toast.revealError", { error: err instanceof Error ? err.message : String(err) })
      );
    }
  }

  async function handleRestore(entryId: string) {
    busyRestoreId = entryId;
    quarantineError = null;
    try {
      const restored = await RestoreFromQuarantine(entryId);
      showToast(t("toast.restoredTo", { path: shortenHomePath(restored.originalPath, homeDir) }));
      await Promise.all([refreshQuarantine(), refreshVolumeInfo()]);
    } catch (err) {
      const msg = formatQuarantineError(err, resolvedLocale);
      quarantineError = msg;
      showToast(msg);
    } finally {
      busyRestoreId = null;
    }
  }

  async function handlePurge(entryIds: string[]) {
    if (entryIds.length === 0 || purging) return;
    purging = true;
    quarantineError = null;
    try {
      const purged = await PurgeQuarantine(entryIds);
      showToast(t("toast.purgedCount", { count: purged.length }));
      void refreshSnapshots();
      await Promise.all([refreshQuarantine(), refreshVolumeInfo()]);
    } catch (err) {
      const msg = formatQuarantineError(err, resolvedLocale);
      quarantineError = msg;
      showToast(msg);
    } finally {
      purging = false;
    }
  }

  onMount(() => {
    const mediaQuery = window.matchMedia("(prefers-color-scheme: dark)");
    systemPrefersDark = mediaQuery.matches;
    const onThemeMediaChange = (event: MediaQueryListEvent) => {
      systemPrefersDark = event.matches;
    };
    mediaQuery.addEventListener("change", onThemeMediaChange);

    const unsubscribers: Array<() => void> = [];
    if (typeof window !== "undefined" && (window as unknown as { runtime?: unknown }).runtime) {
      unsubscribers.push(
        EventsOn("scan:progress", (ev: ProgressEvent) => {
          progress = ev;
        })
      );

      unsubscribers.push(
        EventsOn("scan:observation", (obs: Observation) => {
          if (!obs || !obs.path) return;
          if (!homeDir) {
            const inferred = inferHomeDirFromObservation(obs);
            if (inferred) homeDir = inferred;
          }

          if (activeScanMode === "full") {
            if (obs.source === "dumps") {
              dumpsObservations = upsertAndSortObservations(dumpsObservations, obs);
            } else {
              overviewObservations = upsertAndSortObservations(overviewObservations, obs);
            }
          } else if (activeScanMode === "dumps") {
            if (obs.category !== "possible_dump" && !obs.path.toLowerCase().endsWith(".hprof")) {
              return;
            }
            dumpsObservations = upsertAndSortObservations(dumpsObservations, obs);
            if (!selectedPath && activeTab === "dumps") {
              selectedPath = dumpsObservations[0]?.path ?? null;
            }
          } else if (activeScanMode === "inspect") {
            const currentRoot = activeScanRoot || drillStack[drillStack.length - 1];
            if (
              currentRoot &&
              obs.path !== currentRoot &&
              !obs.path.startsWith(currentRoot === "/" ? "/" : `${currentRoot}/`)
            ) {
              return;
            }
            inspectObservations = upsertAndSortObservations(inspectObservations, obs);
            if (!selectedPath && activeTab === "overview" && drillStack.length > 0) {
              selectedPath = inspectObservations[0]?.path ?? null;
            }
          } else if (activeScanMode === "retry") {
            const target = resolveRetryObservationTarget(
              retryOrigin,
              retryingPath,
              obs.path,
              drillStack
            );
            if (target === "inspect") {
              inspectObservations = upsertAndSortObservations(inspectObservations, obs);
            } else if (target === "overview") {
              overviewObservations = upsertAndSortObservations(overviewObservations, obs);
            }
          } else if (activeScanMode === "overview") {
            overviewObservations = upsertAndSortObservations(overviewObservations, obs);
            if (!selectedPath && activeTab === "overview" && drillStack.length === 0) {
              selectedPath = overviewObservations[0]?.path ?? null;
            }
          }
        })
      );

      unsubscribers.push(
        EventsOn("scan:done", (ev: ScanDoneEvent) => {
          inFlightScans = Math.max(0, inFlightScans - 1);

          // Ignore completion events from superseded scans while a newer scan is still in flight.
          if (inFlightScans > 0) {
            return;
          }

          if (ev?.mode && activeScanMode && ev.mode !== activeScanMode) {
            return;
          }

          const evRoot = ev?.root ?? "";
          if (
            (activeScanMode === "inspect" || activeScanMode === "retry") &&
            activeScanRoot &&
            evRoot !== activeScanRoot
          ) {
            return;
          }

          const finishedMode = activeScanMode || ev?.mode || null;
          const wasUserCancelled = userCancelled;
          userCancelled = false;
          isScanning = false;
          retryingPath = null;
          retryOrigin = null;
          activeScanMode = null;
          activeScanRoot = "";

          if (finishedMode === "full") {
            if (overviewObservations.length > 0 || dumpsObservations.length > 0 || !ev?.cancelled) {
              hasScanned = true;
              if (activeTab === "overview" && drillStack.length === 0) {
                selectedPath = overviewObservations[0]?.path ?? null;
              } else if (activeTab === "dumps") {
                selectedPath = dumpsObservations[0]?.path ?? null;
              }
            }
          }

          if (ev?.error) {
            showToast(t("toast.scanEndedError", { error: ev.error }));
          } else if (ev?.cancelled && wasUserCancelled) {
            showToast(t("toast.scanStopped"));
          } else if (ev?.mode === "retry" && ev.root && !ev.cancelled) {
            showToast(t("toast.areaResumed", { path: shortenHomePath(ev.root, homeDir) }));
          }
          void refreshSnapshots();
          if (finishedMode === "full" && !ev?.cancelled) {
            void refreshHistory();
          }
        })
      );

      unsubscribers.push(
        EventsOn("quarantine:updated", (entries: QuarantineEntry[]) => {
          quarantineEntries = Array.isArray(entries) ? entries : [];
        })
      );

      unsubscribers.push(
        EventsOn("history:updated", (entries: HistoryEntry[]) => {
          const list = Array.isArray(entries) ? entries : [];
          applyHistoryEntries(list);
          if (
            activeTab === "history" &&
            historyBeforeId &&
            historyAfterId &&
            historyBeforeId !== historyAfterId
          ) {
            void loadScanDiff(historyBeforeId, historyAfterId);
          }
        })
      );
    }

    void refreshVolumeInfo();
    void refreshQuarantine();
    void refreshHistory();
    void refreshSnapshots();
    void loadSettings();

    return () => {
      mediaQuery.removeEventListener("change", onThemeMediaChange);
      for (const unsub of unsubscribers) {
        try {
          unsub();
        } catch {
          // Ignore teardown errors.
        }
      }
      if (toastTimer) clearTimeout(toastTimer);
    };
  });
</script>

<div class="app-window">
  <Topbar
    locale={resolvedLocale}
    {activeTab}
    {volumeInfo}
    quarantineCount={quarantineEntries.length}
    quarantineBytes={stagedQuarantineBytes}
    historyCount={historyEntries.length}
    {isScanning}
    {hasScanned}
    {resolvedTheme}
    onSelectTab={handleSelectTab}
    onRescan={handleRescan}
    onCancel={() => handleCancelScan(false)}
    onToggleTheme={toggleTheme}
  />

  {#if activeTab === "quarantine"}
    <QuarantineView
      locale={resolvedLocale}
      entries={quarantineEntries}
      {homeDir}
      busyEntryId={busyRestoreId}
      {purging}
      errorMessage={quarantineError}
      {snapshotCount}
      onRestore={handleRestore}
      onPurge={handlePurge}
      onDismissError={() => (quarantineError = null)}
      onOpenSnapshots={handleOpenSnapshotsFromQuarantine}
    />
  {:else if activeTab === "history"}
    <HistoryView
      locale={resolvedLocale}
      entries={historyEntries}
      beforeId={historyBeforeId}
      afterId={historyAfterId}
      diff={scanDiff}
      loading={historyLoading}
      errorMessage={historyError}
      {isScanning}
      onSelectBefore={handleSelectHistoryBefore}
      onSelectAfter={handleSelectHistoryAfter}
      onRefresh={refreshHistory}
      onDismissError={() => (historyError = null)}
      onStartScan={handleStartScanFromHistory}
    />
  {:else if activeTab === "settings"}
    {#if settings}
      <SettingsView
        locale={resolvedLocale}
        {settings}
        {homeDir}
        saving={savingSettings}
        errorMessage={settingsError}
        onSave={handleSaveSettings}
        onReset={handleResetSettings}
        onSelectDirectory={handleSelectDirectory}
        onPreviewLanguage={(pref) => (previewLanguage = pref)}
      />
    {:else}
      <section class="settings-fallback">
        <h2>{t("settings.fallbackTitle")}</h2>
        {#if settingsError}
          <p class="fallback-err">{settingsError}</p>
        {:else}
          <p class="fallback-sub">{t("settings.fallbackLoading")}</p>
        {/if}
        <button
          type="button"
          class="btn btn-primary"
          disabled={savingSettings}
          onclick={handleResetSettings}
        >
          {savingSettings ? t("settings.btnRestoring") : t("settings.btnReset")}
        </button>
      </section>
    {/if}
  {:else}
    {#if snapshotsDrawerOpen && activeTab === "overview"}
      <SnapshotsDrawer
        locale={resolvedLocale}
        report={snapshotsReport}
        loading={snapshotsLoading}
        onRefresh={refreshSnapshots}
        onClose={() => (snapshotsDrawerOpen = false)}
        onCopyCommand={handleCopyCommand}
      />
    {/if}

    {#if (isScanning && activeScanMode === "full") || (!hasScanned && (activeTab === "overview" || activeTab === "dumps"))}
      <ScanHub
        locale={resolvedLocale}
        mode={isScanning && activeScanMode === "full" ? "scanning" : "idle"}
        {volumeInfo}
        {settings}
        {homeDir}
        {progress}
        overviewCount={overviewObservations.length}
        dumpsCount={dumpsObservations.length}
        snapshotCount={activeTab === "overview" ? snapshotCount : 0}
        snapshotsOpen={activeTab === "overview" && snapshotsDrawerOpen}
        onStartScan={startFullScan}
        onStopScan={() => handleCancelScan(false)}
        onOpenSettings={() => handleSelectTab("settings")}
        onToggleSnapshots={handleToggleSnapshots}
      />
    {:else}
      <main class="split">
        <section class="list-pane">
          <AreaList
            locale={resolvedLocale}
            mode={activeTab === "dumps" ? "dumps" : "overview"}
            observations={visibleObservations}
            drillStack={activeTab === "overview" ? drillStack : []}
            {homeDir}
            {selectedPath}
            {checkedPaths}
            {isScanning}
            {progress}
            {retryingPath}
            {stagingBusy}
            {includeLargeFiles}
            {minFileMiB}
            minDisplayMiB={settings?.minDisplayMiB ?? 0}
            {snapshotCount}
            snapshotsOpen={snapshotsDrawerOpen}
            {canExport}
            exporting={exportingReport}
            onSelect={handleSelectObservation}
            onToggleCheck={handleToggleCheck}
            onClearChecks={handleClearChecks}
            onDrill={handleDrill}
            onNavigateBreadcrumb={handleNavigateBreadcrumb}
            onRetry={handleRetryArea}
            onBulkStage={handleBulkStage}
            onToggleLargeFiles={handleToggleLargeFiles}
            onChangeMinFileMiB={handleChangeMinFileMiB}
            onToggleSnapshots={handleToggleSnapshots}
            onExport={handleExportReport}
          />
        </section>

        <Inspector
          locale={resolvedLocale}
          observation={selectedObservation}
          {retryingPath}
          {stagingBusy}
          onStage={handleStagePaths}
          onCopyCommand={handleCopyCommand}
          onReveal={handleRevealInFinder}
          onRetry={handleRetryArea}
          onDrill={handleDrill}
        />
      </main>
    {/if}
  {/if}

  {#if toastMessage}
    <div class="toast" role="status" aria-live="polite">{toastMessage}</div>
  {/if}
</div>

<style>
  .app-window {
    height: 100vh;
    width: 100vw;
    display: flex;
    flex-direction: column;
    background: var(--canvas);
    overflow: hidden;
  }

  .split {
    flex: 1;
    display: grid;
    grid-template-columns: minmax(0, 1.65fr) minmax(300px, 1fr);
    min-height: 0;
  }

  .list-pane {
    border-right: 1px solid var(--border);
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }

  .settings-fallback {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 10px;
    padding: 32px;
    text-align: center;
  }

  .settings-fallback h2 {
    margin: 0;
    font-size: 15px;
    font-weight: 600;
    color: var(--text-primary);
  }

  .fallback-err {
    margin: 0;
    max-width: 480px;
    padding: 8px 12px;
    border-radius: 6px;
    border: 1px solid var(--danger-border);
    background: var(--danger-bg);
    color: var(--danger);
    font-size: 12px;
    font-family: var(--font-mono);
    word-break: break-word;
  }

  .fallback-sub {
    margin: 0;
    font-size: 12.5px;
    color: var(--text-secondary);
  }

  .toast {
    position: fixed;
    bottom: 16px;
    right: 16px;
    max-width: 420px;
    background: var(--text-primary);
    color: var(--surface);
    padding: 8px 13px;
    border-radius: 7px;
    font-size: 12px;
    line-height: 1.4;
    z-index: 40;
    pointer-events: none;
  }
</style>
