<script lang="ts">
  import { onMount } from "svelte";
  import {
    CancelScan,
    GetVolumeInfo,
    InspectRoot,
    ListQuarantine,
    PurgeQuarantine,
    RestoreFromQuarantine,
    RetryArea,
    RevealInFinder,
    ScanDumps,
    SelectDirectory,
    StageToQuarantine,
    StartFullScan
  } from "../wailsjs/go/bridge/App";
  import AreaList from "./components/AreaList.svelte";
  import HistoryView from "./components/HistoryView.svelte";
  import Inspector from "./components/Inspector.svelte";
  import QuarantineView from "./components/QuarantineView.svelte";
  import ScanHub from "./components/ScanHub.svelte";
  import SettingsView from "./components/SettingsView.svelte";
  import SnapshotsDrawer from "./components/SnapshotsDrawer.svelte";
  import {
    Button,
    NoticeCallout,
    SidebarNav,
    WindowToolbar,
    type SidebarNavItem
  } from "./design-system";
  import { summarizeStagedQuarantine } from "./lib/areaList";
  import {
    copyTextToClipboard,
    exportReport,
    fetchLocalSnapshots,
    fetchScanDiff,
    fetchScanHistory,
    fetchSettings,
    persistSettings,
    restoreDefaultSettings,
    subscribeBackendEvents
  } from "./lib/bridge";
  import {
    formatBinaryBytes,
    formatQuarantineError,
    formatVolumeUsedPercent,
    splitObservations
  } from "./lib/format";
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
    QuarantineEntry,
    ReportFormat,
    ScanDiff,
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
  let historyReqId = 0;
  let diffReqId = 0;

  let exportingReport = $state(false);
  let showExportMenu = $state(false);
  let exportAnchorEl = $state<HTMLDivElement | null>(null);
  let exportBtnEl = $state<HTMLButtonElement | null>(null);
  let exportMenuPos = $state<{ top: number; left: number }>({ top: 52, left: 0 });

  let errorBanner = $state<string | null>(null);
  let toast = $state<{ message: string; actionLabel?: string; onAction?: () => void } | null>(null);
  let toastTimer: ReturnType<typeof setTimeout> | null = null;
  let toastHovered = $state(false);
  let restoredSinceLastScan = $state(false);
  let selectedHiddenByFilter = $state(false);

  let themePreference = $state<"auto" | ThemeMode>("auto");
  let previewTheme = $state<"auto" | ThemeMode | null>(null);
  let systemPrefersDark = $state(false);
  let previewLanguage = $state<LanguagePreference | null>(null);
  let sidebarCollapsed = $state(false);
  let sidebarUserToggled = false;
  let inspectorCollapsed = $state(false);
  let purgeModalOpen = $state(false);
  let settingsDirty = $state(false);
  let pendingTab = $state<ActiveTab | null>(null);
  let leaveDialogEl = $state<HTMLDivElement | null>(null);
  let leaveStayBtnEl = $state<HTMLButtonElement | null>(null);
  let leaveTriggerEl = $state<HTMLElement | null>(null);
  let searchFocusTick = $state(0);

  let effectiveThemePref = $derived(previewTheme ?? themePreference);
  let resolvedTheme = $derived<ThemeMode>(
    effectiveThemePref === "auto" ? (systemPrefersDark ? "dark" : "light") : effectiveThemePref
  );

  $effect(() => {
    if (typeof document !== "undefined") {
      applyTheme(effectiveThemePref);
    }
  });

  $effect(() => {
    if (pendingTab && leaveStayBtnEl) {
      leaveStayBtnEl.focus();
    }
  });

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

  let stagedQuarantineBytes = $derived(summarizeStagedQuarantine(quarantineEntries).bytes);

  let snapshotCount = $derived(
    snapshotsReport?.available ? snapshotsReport.snapshots.length : 0
  );

  let canExport = $derived(
    (scan.hasScanned || scan.dumpsScannedOnce) &&
      (scan.overviewObservations.length > 0 || scan.dumpsObservations.length > 0)
  );

  let showScanHub = $derived(
    (scan.isScanning &&
      scan.activeScanMode === "full" &&
      scan.overviewObservations.length === 0) ||
      (!scan.isScanning &&
        ((activeTab === "overview" && !scan.hasScanned) ||
          (activeTab === "dumps" && !scan.hasScanned && !scan.dumpsScannedOnce)))
  );

  let volumeUsedPercent = $derived(
    volumeInfo ? formatVolumeUsedPercent(volumeInfo.usedBytes, volumeInfo.totalBytes) : null
  );

  let volumeSummary = $derived(
    volumeInfo
      ? `${formatBinaryBytes(volumeInfo.availableBytes, resolvedLocale)} ${t("topbar.freeSuffix")}`
      : "—"
  );

  let volumeTooltip = $derived(
    volumeInfo
      ? t("topbar.volumeTooltip", {
          used: formatBinaryBytes(volumeInfo.usedBytes, resolvedLocale),
          total: formatBinaryBytes(volumeInfo.totalBytes, resolvedLocale),
          available: formatBinaryBytes(volumeInfo.availableBytes, resolvedLocale)
        })
      : t("topbar.volumeTooltipFallback")
  );

  let navItems = $derived<SidebarNavItem[]>([
    {
      id: "overview",
      label: t("topbar.tabOverview"),
      icon: "overview",
      tooltip: `${t("topbar.tabOverview")} (⌘1)`,
      badge: null
    },
    {
      id: "dumps",
      label: t("topbar.tabDumps"),
      icon: "dumps",
      tooltip: `${t("topbar.tabDumps")} (⌘2)`,
      badge: scan.dumpsObservations.length > 0 ? String(scan.dumpsObservations.length) : null
    },
    {
      id: "quarantine",
      label: t("topbar.tabQuarantine"),
      icon: "quarantine",
      tooltip:
        quarantineEntries.length > 0
          ? `${t("topbar.tabQuarantine")} (⌘3) · ${quarantineEntries.length} (${formatBinaryBytes(stagedQuarantineBytes, resolvedLocale)})`
          : `${t("topbar.tabQuarantine")} (⌘3)`,
      badge: String(quarantineEntries.length),
      badgeWarn: quarantineEntries.length > 0
    },
    {
      id: "history",
      label: t("topbar.tabHistory"),
      icon: "history",
      tooltip: `${t("topbar.tabHistory")} (⌘4)`,
      badge: String(historyEntries.length)
    },
    {
      id: "settings",
      label: t("topbar.tabSettings"),
      icon: "settings",
      tooltip: `${t("topbar.tabSettings")} (⌘,)`,
      badge: null
    }
  ]);

  let overviewMeasuredCount = $derived(splitObservations(scan.overviewObservations).measured.length);
  let liveScanPercent = $derived(
    Math.max(4, Math.min(99, Math.round(scan.progress?.percent ?? 12)))
  );

  let toolbarTitle = $derived.by(() => {
    switch (activeTab) {
      case "overview":
        return t("topbar.tabOverview");
      case "dumps":
        return t("topbar.tabDumps");
      case "quarantine":
        return t("topbar.tabQuarantine");
      case "history":
        return t("topbar.tabHistory");
      case "settings":
        return t("topbar.tabSettings");
    }
  });

  let toolbarSubtitle = $derived.by(() => {
    if (scan.isScanning) return t("topbar.subtitleScanning");
    switch (activeTab) {
      case "overview":
        return scan.hasScanned
          ? t("list.areasDoneShort", {
              done: overviewMeasuredCount,
              total: scan.overviewObservations.length
            })
          : t("topbar.subtitleIdle");
      case "dumps":
        return t("list.filesFound", { count: scan.dumpsObservations.length });
      case "quarantine":
        return quarantineEntries.length > 0
          ? t("topbar.subtitleQuarantine", {
              count: quarantineEntries.length,
              size: formatBinaryBytes(stagedQuarantineBytes, resolvedLocale)
            })
          : "";
      case "history":
        return historyEntries.length > 0
          ? t("topbar.subtitleHistory", { count: historyEntries.length })
          : "";
      case "settings":
        return "";
    }
  });

  let toolbarAction = $derived.by((): { label: string; variant: "primary" | "secondary" } | null => {
    if (
      !scan.hasScanned &&
      activeTab !== "quarantine" &&
      activeTab !== "history" &&
      !(activeTab === "dumps" && scan.dumpsScannedOnce)
    ) {
      return null;
    }
    switch (activeTab) {
      case "overview":
        return {
          label: scan.drillStack.length > 0 ? t("topbar.rescanFolder") : t("topbar.rescan"),
          variant: "primary"
        };
      case "dumps":
        return { label: t("topbar.scanDumps"), variant: "primary" };
      case "quarantine":
        return { label: t("topbar.refreshQuarantine"), variant: "secondary" };
      case "history":
        return { label: t("history.btnRefresh"), variant: "secondary" };
      case "settings":
        return null;
    }
  });

  let exportDisabled = $derived(scan.isScanning || exportingReport || !canExport);

  $effect(() => {
    if (exportDisabled && showExportMenu) {
      showExportMenu = false;
    }
  });

  function toggleExportMenu() {
    if (exportDisabled) return;
    const next = !showExportMenu;
    if (next && exportBtnEl) {
      const rect = exportBtnEl.getBoundingClientRect();
      const menuWidth = 248;
      const clampedLeft = Math.max(
        12,
        Math.min(rect.right - menuWidth, window.innerWidth - menuWidth - 12)
      );
      exportMenuPos = { top: rect.bottom + 6, left: clampedLeft };
      showExportMenu = true;
      queueMicrotask(() => {
        const firstItem = exportAnchorEl?.querySelector<HTMLElement>('[role="menuitem"]');
        firstItem?.focus();
      });
      return;
    }
    showExportMenu = false;
  }

  function handleExportMenuKeydown(event: KeyboardEvent) {
    if (event.key === "Tab") {
      showExportMenu = false;
      return;
    }
    const items = Array.from(
      exportAnchorEl?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? []
    );
    if (items.length === 0) return;
    const idx = items.indexOf(document.activeElement as HTMLElement);
    if (event.key === "ArrowDown") {
      event.preventDefault();
      items[(idx + 1) % items.length].focus();
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      items[(idx - 1 + items.length) % items.length].focus();
    } else if (event.key === "Home") {
      event.preventDefault();
      items[0].focus();
    } else if (event.key === "End") {
      event.preventDefault();
      items[items.length - 1].focus();
    }
  }

  function handleChooseExport(format: ReportFormat) {
    showExportMenu = false;
    queueMicrotask(() => exportBtnEl?.focus());
    if (exportDisabled) return;
    void handleExportReport(format);
  }

  function handleWindowClick(event: MouseEvent) {
    const target = event.target instanceof Node ? event.target : null;
    if (showExportMenu && !(target && exportAnchorEl?.contains(target))) {
      showExportMenu = false;
    }
  }

  function toggleSidebar() {
    sidebarUserToggled = true;
    sidebarCollapsed = !sidebarCollapsed;
    try {
      window.localStorage.setItem("diskledger.sidebarCollapsed", sidebarCollapsed ? "1" : "0");
    } catch {
      // Ignore storage access errors in restricted webviews.
    }
  }

  function closeLeaveDialog() {
    pendingTab = null;
    queueMicrotask(() => leaveTriggerEl?.focus());
  }

  function handleLeaveModalKeydown(event: KeyboardEvent) {
    if (event.key === "Escape") {
      event.preventDefault();
      closeLeaveDialog();
      return;
    }
    if (event.key !== "Tab" || !leaveDialogEl) return;
    const focusables = Array.from(
      leaveDialogEl.querySelectorAll<HTMLElement>(
        'button:not([disabled]), [href], input:not([disabled]), [tabindex]:not([tabindex="-1"])'
      )
    );
    if (focusables.length === 0) return;
    const first = focusables[0];
    const last = focusables[focusables.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  }

  function handleGlobalKeydown(event: KeyboardEvent) {
    if (pendingTab) {
      if (event.key === "Escape") {
        event.preventDefault();
        closeLeaveDialog();
      }
      return;
    }
    if (snapshotsDrawerOpen || purgeModalOpen || purging) {
      return;
    }
    if (event.key === "Escape" && showExportMenu) {
      showExportMenu = false;
      exportBtnEl?.focus();
      return;
    }
    if (event.ctrlKey && event.metaKey && event.key.toLowerCase() === "s") {
      event.preventDefault();
      toggleSidebar();
      return;
    }
    if (event.altKey && event.metaKey && !event.ctrlKey && event.key.toLowerCase() === "i") {
      if ((activeTab === "overview" || activeTab === "dumps") && scan.hasScanned) {
        event.preventDefault();
        inspectorCollapsed = !inspectorCollapsed;
      }
      return;
    }
    if (!event.metaKey || event.ctrlKey || event.altKey) return;
    const key = event.key.toLowerCase();
    if (key === "1") {
      event.preventDefault();
      handleSelectTab("overview");
    } else if (key === "2") {
      event.preventDefault();
      handleSelectTab("dumps");
    } else if (key === "3") {
      event.preventDefault();
      handleSelectTab("quarantine");
    } else if (key === "4") {
      event.preventDefault();
      handleSelectTab("history");
    } else if (key === "5" || key === ",") {
      event.preventDefault();
      handleSelectTab("settings");
    } else if (key === "r" && !scan.isScanning && toolbarAction) {
      event.preventDefault();
      handleRescan();
    } else if (key === "[" && activeTab === "overview" && scan.drillStack.length > 0) {
      event.preventDefault();
      const parentIndex = scan.drillStack.length >= 2 ? scan.drillStack.length - 2 : null;
      void handleNavigateBreadcrumb(parentIndex);
    } else if (key === "f" && (activeTab === "overview" || activeTab === "dumps") && scan.hasScanned) {
      event.preventDefault();
      searchFocusTick += 1;
    }
  }

  function scheduleToastDismiss() {
    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(() => {
      if (!toastHovered) {
        toast = null;
        toastTimer = null;
      }
    }, 3500);
  }

  function showToast(msg: string, action?: { label: string; onAction: () => void }) {
    toast = { message: msg, actionLabel: action?.label, onAction: action?.onAction };
    scheduleToastDismiss();
  }

  function showError(msg: string) {
    errorBanner = msg;
  }

  function applyTheme(pref: "auto" | ThemeMode) {
    const root = document.documentElement;
    if (pref === "auto") {
      root.removeAttribute("data-theme");
    } else {
      root.setAttribute("data-theme", pref);
    }
  }

  function setThemePreference(pref: "auto" | ThemeMode) {
    previewTheme = null;
    themePreference = pref;
    applyTheme(pref);
    try {
      window.localStorage.setItem("diskledger.theme", pref);
    } catch {
      // Ignore storage access errors in restricted webviews.
    }
  }

  function toggleTheme() {
    const next: ThemeMode = resolvedTheme === "dark" ? "light" : "dark";
    setThemePreference(next);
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
      const result = await fetchScanDiff(beforeId, afterId);
      if (reqId !== diffReqId) return;
      scanDiff = result;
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

  function maybeLoadActiveHistoryDiff() {
    if (
      activeTab === "history" &&
      historyBeforeId &&
      historyAfterId &&
      historyBeforeId !== historyAfterId
    ) {
      return loadScanDiff(historyBeforeId, historyAfterId);
    }
    return Promise.resolve();
  }

  async function refreshHistory() {
    const reqId = ++historyReqId;
    historyLoading = true;
    historyError = null;
    try {
      const entries = await fetchScanHistory();
      if (reqId !== historyReqId) return;
      applyHistoryEntries(entries);
      await maybeLoadActiveHistoryDiff();
    } catch (err) {
      if (reqId !== historyReqId) return;
      historyError = err instanceof Error ? err.message : String(err);
    } finally {
      if (reqId === historyReqId) {
        historyLoading = false;
      }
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

  function handleSwapHistory() {
    if (!historyBeforeId || !historyAfterId || historyBeforeId === historyAfterId) return;
    const prevBefore = historyBeforeId;
    historyBeforeId = historyAfterId;
    historyAfterId = prevBefore;
    void loadScanDiff(historyBeforeId, historyAfterId);
  }

  function handleStartScanFromHistory() {
    activeTab = "overview";
    void startFullScan();
  }

  async function refreshSnapshots() {
    const reqId = ++snapshotsReqId;
    snapshotsLoading = true;
    try {
      const report = await fetchLocalSnapshots();
      if (reqId !== snapshotsReqId) return;
      snapshotsReport = report;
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
    snapshotsDrawerOpen = true;
  }

  async function handleExportReport(format: ReportFormat) {
    if (exportingReport || scan.isScanning || !canExport) return;
    exportingReport = true;
    try {
      const result = await exportReport({
        format,
        locale: resolvedLocale,
        volume: volumeInfo,
        homeDir,
        overview: scan.overviewObservations,
        dumps: scan.dumpsObservations,
        drillStack: scan.drillStack,
        inspectObservations: scan.inspectObservations,
        snapshots: snapshotsReport,
        quarantineEntries
      });
      if (result?.cancelled) {
        return;
      }
      if (result?.saved) {
        showToast(t("export.toastSaved", { path: result.displayPath || result.path || "" }));
      }
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      showError(t("export.toastError", { error: msg }));
    } finally {
      exportingReport = false;
    }
  }

  async function loadSettings() {
    try {
      const loaded = await fetchSettings();
      if (loaded) {
        settings = loaded;
        includeLargeFiles = loaded.includeLargeFilesByDefault;
        minFileMiB = loaded.largeFileMiB || 100;
      }
    } catch (err) {
      settingsError = err instanceof Error ? err.message : String(err);
    }
  }

  async function handleSaveSettings(next: Settings, andRescan = false) {
    savingSettings = true;
    settingsError = null;
    try {
      const saved = await persistSettings(next);
      settings = saved;
      settingsDirty = false;
      previewLanguage = null;
      includeLargeFiles = saved.includeLargeFilesByDefault;
      minFileMiB = saved.largeFileMiB || 100;
      const savedLocale = resolveLocale(saved.language);
      if (andRescan) {
        activeTab = "overview";
        void startFullScan();
      } else {
        showToast(
          translate(
            savedLocale,
            scan.hasScanned ? "toast.settingsSavedRescan" : "toast.settingsSaved"
          )
        );
      }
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
      const reset = await restoreDefaultSettings();
      settings = reset;
      settingsDirty = false;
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
      showError(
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
      showError(t(errorKey, { error: err instanceof Error ? err.message : String(err) }));
    }
  }

  async function startFullScan() {
    restoredSinceLastScan = false;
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
    restoredSinceLastScan = false;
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

  function commitSelectTab(tab: ActiveTab) {
    showExportMenu = false;
    errorBanner = null;
    if (activeTab === "settings" && tab !== "settings") {
      // Revert unsaved language and theme previews when navigating away from Settings.
      previewLanguage = null;
      previewTheme = null;
      settingsDirty = false;
    }
    activeTab = tab;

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

  function handleSelectTab(tab: ActiveTab) {
    if (tab === activeTab) return;
    if (activeTab === "settings" && settingsDirty && tab !== "settings") {
      leaveTriggerEl =
        document.activeElement instanceof HTMLElement ? document.activeElement : null;
      pendingTab = tab;
      return;
    }
    commitSelectTab(tab);
  }

  function confirmDiscardAndLeaveSettings() {
    const target = pendingTab;
    pendingTab = null;
    if (target) {
      commitSelectTab(target);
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
      void refreshHistory();
      showToast(t("toast.historyRefreshed"));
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

  function handleToggleCheckAll(paths: string[], checked: boolean) {
    let next: Set<string>;
    let adjusted = false;
    if (!checked) {
      next = new Set([...scan.checkedPaths].filter((p) => !paths.includes(p)));
    } else {
      next = new Set(scan.checkedPaths);
      for (const p of paths) {
        const res = toggleNonOverlappingPath(next, p, true);
        next = res.next;
        if (res.deselected.length > 0) adjusted = true;
      }
    }
    scan = { ...scan, checkedPaths: next };
    if (adjusted) {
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
        showToast(t("toast.stagedCount", { count: staged.length }), {
          label: t("toast.openQuarantine"),
          onAction: () => {
            toast = null;
            handleSelectTab("quarantine");
          }
        });
        await refreshQuarantine();
      }
    } catch (err) {
      showError(formatQuarantineError(err, resolvedLocale));
    } finally {
      stagingBusy = false;
    }
  }

  function handleBulkStage(visibleCheckedPaths: string[]) {
    const paths = pruneOverlappingPaths(visibleCheckedPaths);
    void handleStagePaths(paths);
  }

  async function handleCopyCommand(command: string): Promise<boolean> {
    if (!command) return false;
    const copied = await copyTextToClipboard(command);
    if (copied) {
      showToast(t("toast.commandCopied"));
    } else {
      showError(t("toast.commandCopyFailed"));
    }
    return copied;
  }

  async function handleCopyPath(path: string): Promise<boolean> {
    if (!path) return false;
    const copied = await copyTextToClipboard(path);
    if (copied) {
      showToast(t("toast.pathCopied"));
    } else {
      showError(t("toast.pathCopyFailed"));
    }
    return copied;
  }

  async function handleRevealInFinder(path: string) {
    try {
      await RevealInFinder(path);
    } catch (err) {
      showError(
        t("toast.revealError", { error: err instanceof Error ? err.message : String(err) })
      );
    }
  }

  async function handleRestore(entryId: string) {
    busyRestoreId = entryId;
    quarantineError = null;
    try {
      const restored = await RestoreFromQuarantine(entryId);
      restoredSinceLastScan = true;
      showToast(t("toast.restoredTo", { path: shortenHomePath(restored.originalPath, homeDir) }));
      await Promise.all([refreshQuarantine(), refreshVolumeInfo()]);
    } catch (err) {
      quarantineError = formatQuarantineError(err, resolvedLocale);
    } finally {
      busyRestoreId = null;
    }
  }

  async function handlePurge(entryIds: string[]): Promise<{ ok: boolean; error?: string }> {
    if (entryIds.length === 0 || purging) return { ok: false };
    purging = true;
    quarantineError = null;
    try {
      const purged = await PurgeQuarantine(entryIds);
      showToast(
        purged.length === 1
          ? t("toast.purgedCountOne")
          : t("toast.purgedCount", { count: purged.length })
      );
      void refreshSnapshots();
      await Promise.all([refreshQuarantine(), refreshVolumeInfo()]);
      return { ok: true };
    } catch (err) {
      const msg = formatQuarantineError(err, resolvedLocale);
      quarantineError = msg;
      return { ok: false, error: msg };
    } finally {
      purging = false;
    }
  }

  onMount(() => {
    try {
      const storedTheme = window.localStorage.getItem("diskledger.theme");
      if (storedTheme === "light" || storedTheme === "dark" || storedTheme === "auto") {
        themePreference = storedTheme;
        applyTheme(storedTheme);
      }
    } catch {
      // Ignore storage access errors.
    }

    try {
      const stored = window.localStorage.getItem("diskledger.sidebarCollapsed");
      if (stored === "1" || stored === "0") {
        sidebarCollapsed = stored === "1";
      } else {
        sidebarCollapsed = window.innerWidth < 900;
      }
    } catch {
      sidebarCollapsed = window.innerWidth < 900;
    }

    const onWindowResize = () => {
      if (!sidebarUserToggled) {
        sidebarCollapsed = window.innerWidth < 900;
      }
    };
    window.addEventListener("resize", onWindowResize);

    const mediaQuery = window.matchMedia("(prefers-color-scheme: dark)");
    systemPrefersDark = mediaQuery.matches;
    const onThemeMediaChange = (event: MediaQueryListEvent) => {
      systemPrefersDark = event.matches;
    };
    mediaQuery.addEventListener("change", onThemeMediaChange);

    const unsubscribeBackend = subscribeBackendEvents({
      onProgress: (ev) => {
        scan = { ...scan, progress: ev };
      },
      onObservation: (obs) => {
        if (!obs || !obs.path) return;
        if (!homeDir) {
          const inferred = inferHomeDirFromObservation(obs);
          if (inferred) homeDir = inferred;
        }
        scan = applyObservationEvent(scan, obs, activeTab);
      },
      onScanDone: (ev) => {
        const outcome = applyScanDoneEvent(scan, ev, activeTab);
        if (
          !outcome.ignored &&
          outcome.finishedMode === "full" &&
          activeTab === "overview" &&
          outcome.next.drillStack.length === 0
        ) {
          const largest = [...outcome.next.overviewObservations].sort(
            (a, b) => (b.allocatedBytes ?? -1) - (a.allocatedBytes ?? -1)
          )[0];
          scan = { ...outcome.next, selectedPath: largest?.path ?? outcome.next.selectedPath };
        } else {
          scan = outcome.next;
        }
        if (outcome.ignored) {
          return;
        }
        if (ev?.error) {
          showError(t("toast.scanEndedError", { error: ev.error }));
        } else if (ev?.cancelled && outcome.wasUserCancelled) {
          showToast(t("toast.scanStopped"));
        } else if (ev?.mode === "retry" && ev.root && !ev.cancelled) {
          showToast(t("toast.areaResumed", { path: shortenHomePath(ev.root, homeDir) }));
        }
        void refreshSnapshots();
      },
      onQuarantineUpdated: (entries) => {
        quarantineEntries = entries;
      },
      onHistoryUpdated: (entries) => {
        historyReqId++;
        applyHistoryEntries(entries);
        void maybeLoadActiveHistoryDiff();
      }
    });

    void refreshVolumeInfo();
    void refreshQuarantine();
    void refreshHistory();
    void refreshSnapshots();
    void loadSettings();

    return () => {
      window.removeEventListener("resize", onWindowResize);
      mediaQuery.removeEventListener("change", onThemeMediaChange);
      unsubscribeBackend();
      if (toastTimer) clearTimeout(toastTimer);
    };
  });
</script>

<svelte:window onclick={handleWindowClick} onkeydown={handleGlobalKeydown} />

<div class="app-window">
  <SidebarNav
    appTitle="DiskLedger"
    navAriaLabel={t("topbar.tabsAria")}
    items={navItems}
    activeId={activeTab}
    collapsed={sidebarCollapsed}
    collapseAriaLabel={t("topbar.toggleSidebar")}
    volumeLabel={t("topbar.volumeDefault")}
    {volumeSummary}
    volumePercent={volumeUsedPercent}
    {volumeTooltip}
    onSelect={(id) => handleSelectTab(id as ActiveTab)}
    onToggleCollapse={toggleSidebar}
  >
    {#snippet bottomExtra()}
      {#if snapshotCount > 0}
        <button
          type="button"
          class="toolbar-pill sidebar-snap-pill has-snapshots"
          class:is-active={snapshotsDrawerOpen}
          aria-expanded={snapshotsDrawerOpen}
          aria-label={t("snapshots.pillAria", { count: snapshotCount })}
          onclick={handleToggleSnapshots}
        >
          {t("snapshots.pillLabel", { count: snapshotCount })}
        </button>
      {/if}
    {/snippet}

    {#snippet footerActions()}
      <Button
        variant="subtle"
        onclick={toggleTheme}
        title={resolvedTheme === "dark" ? t("topbar.themeToLight") : t("topbar.themeToDark")}
        ariaLabel={resolvedTheme === "dark" ? t("topbar.themeToLight") : t("topbar.themeToDark")}
      >
        {#if resolvedTheme === "dark"}
          <svg width="13" height="13" viewBox="0 0 14 14" fill="none" aria-hidden="true">
            <circle cx="7" cy="7" r="2.7" stroke="currentColor" stroke-width="1.2" />
            <path
              d="M7 1.4V2.6M7 11.4V12.6M1.4 7H2.6M11.4 7H12.6M3.04 3.04L3.9 3.9M10.1 10.1L10.96 10.96M10.96 3.04L10.1 3.9M3.9 10.1L3.04 10.96"
              stroke="currentColor"
              stroke-width="1.2"
              stroke-linecap="round"
            />
          </svg>
        {:else}
          <svg width="13" height="13" viewBox="0 0 14 14" fill="none" aria-hidden="true">
            <path
              d="M11.4 8.6A4.7 4.7 0 0 1 5.4 2.6a4.7 4.7 0 1 0 6 6Z"
              stroke="currentColor"
              stroke-width="1.2"
              stroke-linecap="round"
              stroke-linejoin="round"
            />
          </svg>
        {/if}
        {#if !sidebarCollapsed}
          <span>{resolvedTheme === "dark" ? t("topbar.themeSwitchToLight") : t("topbar.themeSwitchToDark")}</span>
        {/if}
      </Button>
    {/snippet}
  </SidebarNav>

  <div class="workspace-shell">
    <WindowToolbar title={toolbarTitle} subtitle={toolbarSubtitle}>
      {#snippet actions()}
        {#if activeTab === "overview" || activeTab === "dumps"}
          <div class="export-anchor" bind:this={exportAnchorEl}>
            <button
              bind:this={exportBtnEl}
              type="button"
              class="toolbar-pill"
              disabled={exportDisabled}
              aria-expanded={showExportMenu && !exportDisabled}
              aria-haspopup="menu"
              aria-label={t("export.buttonAria")}
              title={t("export.buttonAria")}
              onclick={toggleExportMenu}
            >
              <span>{exportingReport ? t("export.exporting") : t("export.button")}</span>
              <svg width="10" height="10" viewBox="0 0 10 10" fill="none" aria-hidden="true">
                <path d="M2.5 3.8L5 6.3L7.5 3.8" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round" />
              </svg>
            </button>

            {#if showExportMenu && !exportDisabled}
              <div
                class="export-popover"
                role="menu"
                tabindex="-1"
                aria-label={t("export.menuAria")}
                style:top={`${exportMenuPos.top}px`}
                style:left={`${exportMenuPos.left}px`}
                onkeydown={handleExportMenuKeydown}
              >
                <button
                  type="button"
                  class="export-option"
                  role="menuitem"
                  onclick={() => handleChooseExport("markdown")}
                >
                  <strong>{t("export.markdownTitle")}</strong>
                  <span>{t("export.markdownDesc")}</span>
                </button>
                <button
                  type="button"
                  class="export-option"
                  role="menuitem"
                  onclick={() => handleChooseExport("json")}
                >
                  <strong>{t("export.jsonTitle")}</strong>
                  <span>{t("export.jsonDesc")}</span>
                </button>
              </div>
            {/if}
          </div>
        {/if}

        {#if (activeTab === "overview" || activeTab === "dumps") && (scan.hasScanned || (activeTab === "dumps" && scan.dumpsScannedOnce))}
          <button
            type="button"
            class="toolbar-pill"
            class:is-active={!inspectorCollapsed}
            aria-pressed={!inspectorCollapsed}
            aria-label={t("topbar.toggleInspector")}
            title={`${t("topbar.toggleInspector")} (⌥⌘I)`}
            onclick={() => (inspectorCollapsed = !inspectorCollapsed)}
          >
            <svg width="13" height="13" viewBox="0 0 14 14" fill="none" aria-hidden="true">
              <path
                d="M2.2 3.2C2.2 2.65 2.65 2.2 3.2 2.2H10.8C11.35 2.2 11.8 2.65 11.8 3.2V10.8C11.8 11.35 11.35 11.8 10.8 11.8H3.2C2.65 11.8 2.2 11.35 2.2 10.8V3.2ZM8.8 2.2V11.8"
                stroke="currentColor"
                stroke-width="1.2"
                stroke-linecap="round"
              />
            </svg>
            <span>{t("topbar.inspectorLabel")}</span>
          </button>
        {/if}

        {#if scan.isScanning}
          <Button variant="secondary" onclick={() => handleCancelScan(false)}>
            {t("topbar.stop")}
          </Button>
        {:else if toolbarAction}
          <Button
            variant={toolbarAction.variant}
            title={`${toolbarAction.label} (⌘R)`}
            onclick={handleRescan}
          >
            {toolbarAction.label}
          </Button>
        {/if}
      {/snippet}
    </WindowToolbar>

    <main class="workspace-main">
      {#if errorBanner}
        <div class="app-error-bar">
          <NoticeCallout tone="danger" role="alert">
            <span class="app-error-text">{errorBanner}</span>
            {#snippet actions()}
              <Button
                variant="subtle"
                ariaLabel={t("toast.dismissAria")}
                onclick={() => (errorBanner = null)}
              >
                {t("quarantine.btnClose")}
              </Button>
            {/snippet}
          </NoticeCallout>
        </div>
      {/if}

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
          onOpenHistory={() => handleSelectTab("history")}
          onRunVerificationScan={() => {
            activeTab = "overview";
            void startFullScan();
          }}
          onGoToOverview={() => handleSelectTab("overview")}
          onModalOpenChange={(open) => (purgeModalOpen = open)}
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
          onSwap={handleSwapHistory}
          onDismissError={() => (historyError = null)}
          onStartScan={handleStartScanFromHistory}
          onCopyPath={handleCopyPath}
          onRevealPath={handleRevealInFinder}
        />
      {:else if activeTab === "settings"}
        {#if settings}
          <SettingsView
            locale={resolvedLocale}
            {settings}
            {homeDir}
            saving={savingSettings}
            errorMessage={settingsError}
            hasScanned={scan.hasScanned}
            {themePreference}
            onChangeTheme={setThemePreference}
            onPreviewTheme={(pref) => (previewTheme = pref)}
            onSave={(next) => handleSaveSettings(next, false)}
            onSaveAndRescan={(next) => handleSaveSettings(next, true)}
            onReset={handleResetSettings}
            onSelectDirectory={handleSelectDirectory}
            onPreviewLanguage={(pref) => (previewLanguage = pref)}
            onDirtyChange={(dirty) => (settingsDirty = dirty)}
          />
        {:else}
          <section class="settings-fallback">
            <h2>{t("settings.fallbackTitle")}</h2>
            {#if settingsError}
              <p class="fallback-err">{settingsError}</p>
            {:else}
              <p class="fallback-sub">{t("settings.fallbackLoading")}</p>
            {/if}
            <Button variant="primary" disabled={savingSettings} onclick={handleResetSettings}>
              {savingSettings ? t("settings.btnRestoring") : t("settings.btnReset")}
            </Button>
          </section>
        {/if}
      {:else if showScanHub}
        <ScanHub
          locale={resolvedLocale}
          mode={scan.isScanning && scan.activeScanMode === "full" ? "scanning" : "idle"}
          targetTab={activeTab === "dumps" ? "dumps" : "overview"}
          showVolume={sidebarCollapsed}
          {volumeInfo}
          {settings}
          {homeDir}
          progress={scan.progress}
          overviewCount={scan.overviewObservations.length}
          dumpsCount={scan.dumpsObservations.length}
          snapshotCount={activeTab === "overview" ? snapshotCount : 0}
          snapshotsOpen={activeTab === "overview" && snapshotsDrawerOpen}
          onStartScan={startFullScan}
          onStartDumpsScan={startDumpsScan}
          onStopScan={() => handleCancelScan(false)}
          onOpenSettings={() => handleSelectTab("settings")}
          onToggleSnapshots={handleToggleSnapshots}
        />
      {:else}
        {#if scan.isScanning && scan.activeScanMode === "full"}
          <div
            class="live-scan-bar"
            role="progressbar"
            aria-label={t("topbar.subtitleScanning")}
            aria-valuemin={0}
            aria-valuemax={100}
            aria-valuenow={liveScanPercent}
          >
            <div class="live-scan-fill" style:width={`${liveScanPercent}%`}></div>
          </div>
        {/if}
        <div class="split" class:inspector-hidden={inspectorCollapsed}>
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
              {searchFocusTick}
              staleAfterRestore={restoredSinceLastScan}
              onSelect={handleSelectObservation}
              onActivateRow={() => {
                if (inspectorCollapsed) inspectorCollapsed = false;
              }}
              onToggleCheck={handleToggleCheck}
              onToggleCheckAll={handleToggleCheckAll}
              onClearChecks={handleClearChecks}
              onDrill={handleDrill}
              onNavigateBreadcrumb={handleNavigateBreadcrumb}
              onRetry={handleRetryArea}
              onRescan={handleRescan}
              onBulkStage={handleBulkStage}
              onToggleLargeFiles={handleToggleLargeFiles}
              onChangeMinFileMiB={handleChangeMinFileMiB}
              onSelectedVisibilityChange={(hidden) => (selectedHiddenByFilter = hidden)}
            />
          </section>

          {#if !inspectorCollapsed}
            <Inspector
              locale={resolvedLocale}
              observation={selectedObservation}
              retryingPath={scan.retryingPath}
              {stagingBusy}
              hiddenByFilter={selectedHiddenByFilter}
              onStage={handleStagePaths}
              onCopyCommand={handleCopyCommand}
              onCopyPath={handleCopyPath}
              onReveal={handleRevealInFinder}
              onRetry={handleRetryArea}
              onDrill={handleDrill}
            />
          {/if}
        </div>
      {/if}

      {#if snapshotsDrawerOpen}
        <SnapshotsDrawer
          locale={resolvedLocale}
          report={snapshotsReport}
          loading={snapshotsLoading}
          onRefresh={refreshSnapshots}
          onClose={() => (snapshotsDrawerOpen = false)}
          onCopyCommand={handleCopyCommand}
        />
      {/if}
    </main>
  </div>

  {#if pendingTab}
    <div
      class="leave-backdrop"
      role="presentation"
      onclick={closeLeaveDialog}
    >
      <div
        bind:this={leaveDialogEl}
        class="leave-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="leave-settings-title"
        tabindex="-1"
        onclick={(e) => e.stopPropagation()}
        onkeydown={handleLeaveModalKeydown}
      >
        <h2 id="leave-settings-title">{t("settings.leaveConfirmTitle")}</h2>
        <p>{t("settings.leaveConfirmBody")}</p>
        <div class="leave-actions">
          <Button bind:element={leaveStayBtnEl} variant="secondary" onclick={closeLeaveDialog}>
            {t("settings.btnStay")}
          </Button>
          <Button variant="danger" onclick={confirmDiscardAndLeaveSettings}>
            {t("settings.btnDiscardLeave")}
          </Button>
        </div>
      </div>
    </div>
  {/if}

  {#if toast}
    <div
      class="toast"
      role="status"
      aria-live="polite"
      onmouseenter={() => {
        toastHovered = true;
        if (toastTimer) {
          clearTimeout(toastTimer);
          toastTimer = null;
        }
      }}
      onmouseleave={() => {
        toastHovered = false;
        scheduleToastDismiss();
      }}
      onfocusin={() => {
        toastHovered = true;
        if (toastTimer) {
          clearTimeout(toastTimer);
          toastTimer = null;
        }
      }}
      onfocusout={() => {
        toastHovered = false;
        scheduleToastDismiss();
      }}
    >
      <span>{toast.message}</span>
      {#if toast.actionLabel && toast.onAction}
        <button type="button" class="toast-action" onclick={toast.onAction}>
          {toast.actionLabel}
        </button>
      {/if}
      <button
        type="button"
        class="toast-dismiss"
        aria-label={t("toast.dismissAria")}
        onclick={() => {
          toast = null;
          if (toastTimer) {
            clearTimeout(toastTimer);
            toastTimer = null;
          }
        }}
      >
        <svg width="12" height="12" viewBox="0 0 12 12" fill="none" aria-hidden="true">
          <path d="M2.5 2.5L9.5 9.5M9.5 2.5L2.5 9.5" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" />
        </svg>
      </button>
    </div>
  {/if}
</div>

<style>
  .app-window {
    height: 100vh;
    width: 100vw;
    display: flex;
    flex-direction: row;
    background: transparent;
    overflow: hidden;
  }

  .workspace-shell {
    flex: 1;
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
    background: var(--color-surface);
    overflow: hidden;
  }

  .workspace-main {
    position: relative;
    flex: 1;
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }

  .app-error-bar {
    padding: 8px 14px;
    border-bottom: 1px solid var(--color-border);
    background: var(--color-bg);
    flex-shrink: 0;
  }

  .app-error-text {
    user-select: text;
    word-break: break-word;
  }

  .toolbar-pill {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 28px;
    padding: 0 10px;
    border-radius: var(--radius-md);
    border: 1px solid var(--color-border);
    background: var(--color-subtle);
    color: var(--color-text-secondary);
    font-family: var(--font-ui);
    font-size: var(--text-xs);
    font-weight: var(--font-weight-medium);
    cursor: pointer;
    white-space: nowrap;
  }

  .toolbar-pill:hover:not(:disabled) {
    color: var(--color-text);
    border-color: var(--color-border-strong);
  }

  .toolbar-pill:disabled {
    opacity: var(--opacity-disabled);
    cursor: not-allowed;
  }

  .toolbar-pill.has-snapshots {
    border-color: var(--color-warn-border);
    background: var(--color-warn-soft);
    color: var(--color-warn);
  }

  .toolbar-pill.is-active {
    border-color: var(--color-primary-text);
    color: var(--color-primary-text);
  }

  .export-anchor {
    position: relative;
  }

  .export-popover {
    position: fixed;
    z-index: 45;
    width: 248px;
    padding: 6px;
    border-radius: var(--radius-lg);
    background: var(--color-surface);
    box-shadow: var(--shadow-overlay);
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .export-option {
    border: 0;
    background: transparent;
    border-radius: var(--radius-md);
    padding: 8px 10px;
    text-align: left;
    cursor: pointer;
    display: flex;
    flex-direction: column;
    gap: 2px;
    font-family: var(--font-ui);
  }

  .export-option:hover {
    background: var(--color-subtle);
  }

  .export-option strong {
    font-size: var(--text-xs);
    font-weight: var(--font-weight-semibold);
    color: var(--color-text);
  }

  .export-option span {
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
  }

  .sidebar-snap-pill {
    width: 100%;
    justify-content: center;
  }

  .split {
    flex: 1;
    display: grid;
    grid-template-columns: minmax(0, 1fr) clamp(260px, 34%, var(--container-inspector));
    min-height: 0;
  }

  .split.inspector-hidden {
    grid-template-columns: minmax(0, 1fr);
  }

  .split.inspector-hidden .list-pane {
    border-right: 0;
  }

  .list-pane {
    border-right: 1px solid var(--color-border);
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
    font-size: var(--text-md);
    font-weight: var(--font-weight-semibold);
    color: var(--color-text);
  }

  .fallback-err {
    margin: 0;
    max-width: 480px;
    padding: 8px 12px;
    border-radius: var(--radius-md);
    border: 1px solid var(--color-danger-border);
    background: var(--color-danger-soft);
    color: var(--color-danger-text);
    font-size: var(--text-xs);
    font-family: var(--font-mono);
    word-break: break-word;
  }

  .fallback-sub {
    margin: 0;
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
  }

  .leave-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.42);
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 20px;
    z-index: 50;
  }

  .leave-dialog {
    width: 100%;
    max-width: 400px;
    background: var(--color-surface);
    border-radius: var(--radius-lg);
    padding: 18px;
    box-shadow: var(--shadow-modal);
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .leave-dialog h2 {
    margin: 0;
    font-size: var(--text-lg);
    font-weight: var(--font-weight-semibold);
    color: var(--color-text);
  }

  .leave-dialog p {
    margin: 0;
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
  }

  .leave-actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 6px;
  }

  .toast {
    position: fixed;
    bottom: 18px;
    right: 18px;
    max-width: 460px;
    background: var(--color-surface);
    color: var(--color-text);
    padding: 8px 10px 8px 14px;
    border-radius: var(--radius-md);
    box-shadow: var(--shadow-overlay);
    font-size: var(--text-xs);
    line-height: var(--leading-normal);
    z-index: 60;
    display: flex;
    align-items: center;
    gap: 10px;
    user-select: text;
  }

  .toast-action {
    border: 0;
    background: var(--color-primary-soft);
    color: var(--color-primary-text);
    font-family: var(--font-ui);
    font-size: var(--text-xs);
    font-weight: var(--font-weight-semibold);
    min-height: 24px;
    padding: 0 9px;
    border-radius: var(--radius-sm);
    cursor: pointer;
    white-space: nowrap;
    flex-shrink: 0;
  }

  .toast-action:hover {
    text-decoration: underline;
    text-underline-offset: 2px;
  }

  .live-scan-bar {
    height: 3px;
    width: 100%;
    background: var(--color-subtle);
    overflow: hidden;
    flex-shrink: 0;
  }

  .live-scan-fill {
    height: 100%;
    background: var(--color-primary-text);
    transition: width var(--motion-panel);
  }

  .toast-dismiss {
    border: 0;
    background: transparent;
    color: var(--color-text-secondary);
    width: 24px;
    height: 24px;
    border-radius: var(--radius-sm);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
    flex-shrink: 0;
  }

  .toast-dismiss:hover {
    background: var(--color-subtle);
    color: var(--color-text);
  }

  @media (prefers-reduced-motion: reduce) {
    .live-scan-fill {
      transition: none;
    }
  }
</style>
