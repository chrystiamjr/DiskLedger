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
  import { formatQuarantineError } from "./lib/format";
  import {
    inferHomeDirFromObservation,
    pruneOverlappingPaths,
    shortenHomePath,
    toggleNonOverlappingPath
  } from "./lib/paths";
  import {
    applyObservationEvent,
    applyScanDoneEvent,
    applyStagedRemoval,
    beginScanTransition,
    createInitialScanState,
    getVisibleObservations,
    rollbackScanTransition,
    shouldCancelOnNavigateOverview,
    type ScanCoordinatorState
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

  let scan = $state<ScanCoordinatorState>(createInitialScanState());
  let includeLargeFiles = $state(false);
  let minFileMiB = $state(100);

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

  let visibleObservations = $derived(getVisibleObservations(scan, activeTab));

  let selectedObservation = $derived.by(() => {
    if (!scan.selectedPath) return null;
    return visibleObservations.find((obs) => obs.path === scan.selectedPath) ?? null;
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
    scan.hasScanned &&
      (scan.overviewObservations.length > 0 || scan.dumpsObservations.length > 0)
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
    const list =
      scan.drillStack.length > 0 ? scan.inspectObservations : scan.overviewObservations;
    if (!scan.selectedPath || !list.some((obs) => obs.path === scan.selectedPath)) {
      scan = { ...scan, selectedPath: list[0]?.path ?? null };
    }
  }

  async function handleExportReport(format: ReportFormat) {
    if (exportingReport || scan.isScanning || !canExport) return;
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
        overview: scan.overviewObservations,
        dumps: scan.dumpsObservations,
        drillPath:
          scan.drillStack.length > 0 ? scan.drillStack[scan.drillStack.length - 1] : "",
        drillItems: scan.drillStack.length > 0 ? scan.inspectObservations : [],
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
          scan.hasScanned ? "toast.settingsSavedRescan" : "toast.settingsSaved"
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

  async function runScanTransition(
    req: Parameters<typeof beginScanTransition>[1],
    rpc: () => Promise<void>,
    errorKey: "toast.scanStartError" | "toast.inspectError" | "toast.dumpsError" | "toast.retryError",
    nextTab?: ActiveTab
  ) {
    const prevTab = activeTab;
    const { next, rollback } = beginScanTransition(scan, req);
    if (nextTab) activeTab = nextTab;
    scan = next;
    try {
      await rpc();
    } catch (err) {
      activeTab = prevTab;
      scan = rollbackScanTransition(scan, rollback);
      showToast(t(errorKey, { error: err instanceof Error ? err.message : String(err) }));
    }
  }

  async function startFullScan() {
    await runScanTransition(
      { mode: "full", includeDumps: settings?.presets.hprofDumps ?? true },
      () => StartFullScan(),
      "toast.scanStartError",
      "overview"
    );
  }

  async function startInspectScan(rootPath: string, nextDrillStack?: string[]) {
    await runScanTransition(
      { mode: "inspect", rootPath, nextDrillStack },
      () =>
        InspectRoot(
          rootPath,
          includeLargeFiles,
          minFileMiB,
          settings?.budgetSeconds || DEFAULT_INSPECT_BUDGET
        ),
      "toast.inspectError"
    );
  }

  async function startDumpsScan() {
    await runScanTransition({ mode: "dumps" }, () => ScanDumps(), "toast.dumpsError");
  }

  async function handleRetryArea(path: string, budgetSeconds: number) {
    await runScanTransition(
      { mode: "retry", path },
      () => RetryArea(path, budgetSeconds),
      "toast.retryError"
    );
  }

  async function handleCancelScan(silent = false) {
    scan = { ...scan, userCancelled: silent !== true };
    try {
      await CancelScan();
    } catch {
      scan = { ...scan, userCancelled: false };
    }
  }

  function handleSelectTab(tab: ActiveTab) {
    if (tab === activeTab) return;
    if (activeTab === "settings" && tab !== "settings") {
      // Revert unsaved language preview when navigating away from Settings.
      previewLanguage = null;
    }
    activeTab = tab;
    scan = { ...scan, checkedPaths: new Set() };

    if (tab === "dumps") {
      if (!scan.isScanning && scan.hasScanned && !scan.dumpsScannedOnce) {
        void startDumpsScan();
      } else {
        scan = { ...scan, selectedPath: scan.dumpsObservations[0]?.path ?? null };
      }
    } else if (tab === "overview") {
      const list =
        scan.drillStack.length > 0 ? scan.inspectObservations : scan.overviewObservations;
      scan = { ...scan, selectedPath: list[0]?.path ?? null };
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
    if (scan.drillStack.length > 0) {
      void startInspectScan(scan.drillStack[scan.drillStack.length - 1]);
    } else {
      void startFullScan();
    }
  }

  function handleDrill(path: string) {
    const nextStack =
      scan.drillStack[scan.drillStack.length - 1] !== path
        ? [...scan.drillStack, path]
        : scan.drillStack;
    void startInspectScan(path, nextStack);
  }

  async function handleNavigateBreadcrumb(index: number | null) {
    if (index === null) {
      if (shouldCancelOnNavigateOverview(scan.isScanning, scan.activeScanMode)) {
        await handleCancelScan(true);
      }
      scan = {
        ...scan,
        drillStack: [],
        checkedPaths: new Set(),
        selectedPath: scan.overviewObservations[0]?.path ?? null
      };
      return;
    }
    const target = scan.drillStack[index];
    if (!target) return;
    void startInspectScan(target, scan.drillStack.slice(0, index + 1));
  }

  function handleToggleLargeFiles(enabled: boolean) {
    includeLargeFiles = enabled;
    if (scan.drillStack.length > 0) {
      void startInspectScan(scan.drillStack[scan.drillStack.length - 1]);
    }
  }

  function handleChangeMinFileMiB(mib: number) {
    minFileMiB = mib;
    if (includeLargeFiles && scan.drillStack.length > 0) {
      void startInspectScan(scan.drillStack[scan.drillStack.length - 1]);
    }
  }

  function handleSelectObservation(obs: Observation) {
    scan = { ...scan, selectedPath: obs.path };
  }

  function handleToggleCheck(path: string, checked: boolean) {
    const { next, deselected } = toggleNonOverlappingPath(scan.checkedPaths, path, checked);
    scan = { ...scan, checkedPaths: next };
    if (deselected.length > 0) {
      showToast(t("toast.overlapAdjusted"));
    }
  }

  function handleClearChecks() {
    scan = { ...scan, checkedPaths: new Set() };
  }

  async function handleStagePaths(paths: string[]) {
    if (paths.length === 0 || stagingBusy) return;
    stagingBusy = true;
    quarantineError = null;
    try {
      const staged = await StageToQuarantine(paths);
      const stagedPaths = staged.map((entry) => entry.originalPath);
      if (stagedPaths.length > 0) {
        scan = applyStagedRemoval(scan, stagedPaths, activeTab);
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
          scan = { ...scan, progress: ev };
        })
      );

      unsubscribers.push(
        EventsOn("scan:observation", (obs: Observation) => {
          if (!obs || !obs.path) return;
          if (!homeDir) {
            const inferred = inferHomeDirFromObservation(obs);
            if (inferred) homeDir = inferred;
          }
          scan = applyObservationEvent(scan, obs, activeTab);
        })
      );

      unsubscribers.push(
        EventsOn("scan:done", (ev: ScanDoneEvent) => {
          const outcome = applyScanDoneEvent(scan, ev, activeTab);
          scan = outcome.next;
          if (outcome.ignored) {
            return;
          }
          if (ev?.error) {
            showToast(t("toast.scanEndedError", { error: ev.error }));
          } else if (ev?.cancelled && outcome.wasUserCancelled) {
            showToast(t("toast.scanStopped"));
          } else if (ev?.mode === "retry" && ev.root && !ev.cancelled) {
            showToast(t("toast.areaResumed", { path: shortenHomePath(ev.root, homeDir) }));
          }
          void refreshSnapshots();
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
    isScanning={scan.isScanning}
    hasScanned={scan.hasScanned}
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
      isScanning={scan.isScanning}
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

    {#if (scan.isScanning && scan.activeScanMode === "full") || (!scan.hasScanned && (activeTab === "overview" || activeTab === "dumps"))}
      <ScanHub
        locale={resolvedLocale}
        mode={scan.isScanning && scan.activeScanMode === "full" ? "scanning" : "idle"}
        {volumeInfo}
        {settings}
        {homeDir}
        progress={scan.progress}
        overviewCount={scan.overviewObservations.length}
        dumpsCount={scan.dumpsObservations.length}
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
            drillStack={activeTab === "overview" ? scan.drillStack : []}
            {homeDir}
            selectedPath={scan.selectedPath}
            checkedPaths={scan.checkedPaths}
            isScanning={scan.isScanning}
            progress={scan.progress}
            retryingPath={scan.retryingPath}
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
          retryingPath={scan.retryingPath}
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
