<script lang="ts">
  import { Button, Checkbox, ModeBadge, NoticeCallout, StorageRow, type StorageRowIndicator } from "../design-system";
  import {
    computeBarWidth,
    computeMaxAllocatedBytes,
    formatAttentionSubtext,
    formatRowSubtext,
    summarizeCheckedObservations
  } from "../lib/areaList";
  import {
    filterByMinAgeDays,
    filterByMinDisplayMiB,
    formatBinaryBytes,
    formatElapsed,
    formatStatusShort,
    hasSharedApfsBlocks,
    splitObservations
  } from "../lib/format";
  import { isCriticalProtected } from "../lib/notices";
  import { breadcrumbLabel, shortenHomePath } from "../lib/paths";
  import { translate, type MessageKey } from "../lib/i18n";
  import type { Locale, Observation, ProgressEvent } from "../lib/types";

  type SortKey = "allocated" | "path" | "action";
  type SortDir = "asc" | "desc";

  interface Props {
    locale: Locale;
    mode: "overview" | "dumps";
    observations: Observation[];
    drillStack: string[];
    homeDir: string;
    selectedPath: string | null;
    checkedPaths: ReadonlySet<string>;
    isScanning: boolean;
    progress: ProgressEvent | null;
    retryingPath: string | null;
    stagingBusy: boolean;
    includeLargeFiles: boolean;
    minFileMiB: number;
    minDisplayMiB: number;
    searchFocusTick?: number;
    staleAfterRestore?: boolean;
    onSelect: (obs: Observation) => void;
    onActivateRow?: (obs: Observation) => void;
    onToggleCheck: (path: string, checked: boolean) => void;
    onToggleCheckAll?: (paths: string[], checked: boolean) => void;
    onClearChecks: () => void;
    onDrill: (path: string) => void;
    onNavigateBreadcrumb: (index: number | null) => void;
    onRetry: (path: string, budgetSeconds: number) => void;
    onRescan?: () => void;
    onBulkStage: (paths: string[]) => void;
    onToggleLargeFiles: (enabled: boolean) => void;
    onChangeMinFileMiB: (mib: number) => void;
    onSelectedVisibilityChange?: (hidden: boolean) => void;
  }

  let {
    locale,
    mode,
    observations,
    drillStack,
    homeDir,
    selectedPath,
    checkedPaths,
    isScanning,
    progress,
    retryingPath,
    stagingBusy,
    includeLargeFiles,
    minFileMiB,
    minDisplayMiB,
    searchFocusTick = 0,
    staleAfterRestore = false,
    onSelect,
    onActivateRow,
    onToggleCheck,
    onToggleCheckAll,
    onClearChecks,
    onDrill,
    onNavigateBreadcrumb,
    onRetry,
    onRescan,
    onBulkStage,
    onToggleLargeFiles,
    onChangeMinFileMiB,
    onSelectedVisibilityChange
  }: Props = $props();

  const t = (key: MessageKey, params?: Record<string, string | number>) =>
    translate(locale, key, params);

  let showAllBelowMin = $state(false);
  let minAgeDays = $state(0);
  let searchQuery = $state("");
  let searchInputEl = $state<HTMLInputElement | null>(null);
  let sortKey = $state<SortKey>("allocated");
  let sortDir = $state<SortDir>("desc");

  let showLegend = $state(false);
  let legendAnchorEl = $state<HTMLDivElement | null>(null);
  let legendBtnEl = $state<HTMLButtonElement | null>(null);
  let legendCloseEl = $state<HTMLButtonElement | null>(null);
  let legendPopoverEl = $state<HTMLDivElement | null>(null);
  let legendPos = $state<{ top: number; left: number }>({ top: 92, left: 16 });
  let focusedRowIndex = $state(0);
  let liveAnnouncement = $state("");
  let gridEl = $state<HTMLDivElement | null>(null);
  let lastContextKey = "";

  $effect(() => {
    const contextKey = `${mode}::${drillStack.join("\0")}`;
    if (lastContextKey && contextKey !== lastContextKey) {
      searchQuery = "";
    }
    lastContextKey = contextKey;
  });

  $effect(() => {
    if (searchFocusTick > 0 && searchInputEl) {
      searchInputEl.focus();
      searchInputEl.select();
    }
  });

  function toggleLegend() {
    const next = !showLegend;
    if (next && legendBtnEl) {
      const rect = legendBtnEl.getBoundingClientRect();
      const popWidth = 304;
      const left = Math.max(12, Math.min(rect.right - popWidth, window.innerWidth - popWidth - 12));
      const top = Math.max(12, Math.min(rect.bottom + 6, window.innerHeight - 420));
      legendPos = { top, left };
      showLegend = true;
      queueMicrotask(() => legendCloseEl?.focus());
      return;
    }
    showLegend = false;
    queueMicrotask(() => legendBtnEl?.focus());
  }

  function closeLegend() {
    if (!showLegend) return;
    showLegend = false;
    queueMicrotask(() => legendBtnEl?.focus());
  }

  function handleWindowClick(event: MouseEvent) {
    const target = event.target instanceof Node ? event.target : null;
    if (showLegend && !(target && legendAnchorEl?.contains(target))) {
      showLegend = false;
    }
  }

  function handleWindowKeydown(event: KeyboardEvent) {
    if (event.key === "Escape" && showLegend) {
      event.preventDefault();
      event.stopPropagation();
      showLegend = false;
      legendBtnEl?.focus();
    }
  }

  function handleLegendKeydown(event: KeyboardEvent) {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      closeLegend();
      return;
    }
    if (event.key === "Tab") {
      showLegend = false;
    }
  }

  function toggleSort(key: SortKey) {
    if (sortKey === key) {
      sortDir = sortDir === "desc" ? "asc" : "desc";
    } else {
      sortKey = key;
      sortDir = key === "allocated" ? "desc" : "asc";
    }
  }

  function displayLabel(obs: Observation): string {
    return obs.displayPath || shortenHomePath(obs.path, homeDir);
  }

  function actionSortRank(obs: Observation): number {
    if (obs.actionMode === "quarantine" && obs.eligible) return 0;
    if (obs.actionMode === "guided") return 1;
    if (isCriticalProtected(obs)) return 3;
    return 2;
  }

  let grouped = $derived(splitObservations(observations));
  let filteredBySize = $derived(
    showAllBelowMin
      ? { visible: grouped.measured, hiddenCount: 0 }
      : filterByMinDisplayMiB(grouped.measured, minDisplayMiB)
  );
  let filteredByAge = $derived(
    mode === "overview"
      ? filterByMinAgeDays(filteredBySize.visible, minAgeDays)
      : { visible: filteredBySize.visible, hiddenCount: 0 }
  );
  let filteredBySearch = $derived.by(() => {
    const q = searchQuery.trim().toLowerCase();
    if (!q) return filteredByAge.visible;
    return filteredByAge.visible.filter((obs) => {
      const label = displayLabel(obs).toLowerCase();
      return (
        label.includes(q) ||
        obs.path.toLowerCase().includes(q) ||
        obs.category.toLowerCase().includes(q) ||
        (obs.app || "").toLowerCase().includes(q)
      );
    });
  });

  let measured = $derived.by(() => {
    const list = [...filteredBySearch];
    const dir = sortDir === "asc" ? 1 : -1;
    list.sort((a, b) => {
      const aBytes = a.allocatedBytes ?? -1;
      const bBytes = b.allocatedBytes ?? -1;
      if (sortKey === "allocated") {
        return (aBytes - bBytes) * dir;
      }
      if (sortKey === "path") {
        return displayLabel(a).localeCompare(displayLabel(b)) * dir;
      }
      const rankDiff = (actionSortRank(a) - actionSortRank(b)) * dir;
      if (rankDiff !== 0) return rankDiff;
      return bBytes - aBytes;
    });
    return list;
  });

  let hiddenSmallCount = $derived(filteredBySize.hiddenCount);
  let hiddenRecentCount = $derived(filteredByAge.hiddenCount);
  let attention = $derived.by(() => {
    const q = searchQuery.trim().toLowerCase();
    if (!q) return grouped.attention;
    return grouped.attention.filter((obs) => {
      const label = displayLabel(obs).toLowerCase();
      return (
        label.includes(q) ||
        obs.path.toLowerCase().includes(q) ||
        obs.category.toLowerCase().includes(q) ||
        (obs.app || "").toLowerCase().includes(q)
      );
    });
  });
  let totalRows = $derived(measured.length + attention.length);
  let hasActiveFilterEmpty = $derived(
    observations.length > 0 &&
      measured.length === 0 &&
      Boolean(searchQuery.trim() || hiddenRecentCount > 0 || hiddenSmallCount > 0)
  );
  let eligibleMeasured = $derived(measured.filter((obs) => obs.eligible));
  let checkedEligibleCount = $derived(
    eligibleMeasured.filter((obs) => checkedPaths.has(obs.path)).length
  );
  let allEligibleChecked = $derived(
    eligibleMeasured.length > 0 && checkedEligibleCount === eligibleMeasured.length
  );
  let someEligibleChecked = $derived(
    checkedEligibleCount > 0 && checkedEligibleCount < eligibleMeasured.length
  );

  $effect(() => {
    if (totalRows === 0) {
      focusedRowIndex = 0;
      return;
    }
    if (selectedPath) {
      const measuredIdx = measured.findIndex((obs) => obs.path === selectedPath);
      if (measuredIdx >= 0) {
        focusedRowIndex = measuredIdx;
        return;
      }
      const attIdx = attention.findIndex((obs) => obs.path === selectedPath);
      if (attIdx >= 0) {
        focusedRowIndex = measured.length + attIdx;
        return;
      }
    }
    if (focusedRowIndex >= totalRows) {
      focusedRowIndex = totalRows - 1;
    }
  });

  $effect(() => {
    const selectedHidden = Boolean(
      selectedPath &&
        observations.some((o) => o.path === selectedPath) &&
        !measured.some((o) => o.path === selectedPath) &&
        !attention.some((o) => o.path === selectedPath)
    );
    onSelectedVisibilityChange?.(selectedHidden);
  });

  let maxBytes = $derived(computeMaxAllocatedBytes(measured));
  let checkedSummary = $derived(summarizeCheckedObservations(measured, checkedPaths));
  let hiddenCheckedCount = $derived(Math.max(0, checkedPaths.size - checkedSummary.count));

  function barWidth(obs: Observation): number {
    return computeBarWidth(obs, maxBytes);
  }

  function rowSubtext(obs: Observation): string {
    return formatRowSubtext(obs, { mode, minAgeDays, locale });
  }

  function attentionSubtext(obs: Observation): string {
    return formatAttentionSubtext(obs, locale);
  }

  function resolveIndicator(obs: Observation, critical: boolean): {
    indicator: StorageRowIndicator;
    title?: string;
  } {
    if (obs.eligible) return { indicator: "checkbox" };
    if (critical) return { indicator: "lock", title: t("list.tagDoNotDeleteTitle") };
    if (obs.canDrill) return { indicator: "folder", title: t("list.indicatorFolderTitle") };
    if (obs.actionMode === "guided") {
      return { indicator: "terminal", title: t("list.indicatorTerminalTitle") };
    }
    return { indicator: "lock", title: t("list.tagReadOnly") };
  }

  function handleNavigateRow(currentIdx: number, key: "ArrowUp" | "ArrowDown" | "Home" | "End") {
    if (totalRows === 0) return;
    let nextIdx = currentIdx;
    if (key === "ArrowUp") nextIdx = Math.max(0, currentIdx - 1);
    else if (key === "ArrowDown") nextIdx = Math.min(totalRows - 1, currentIdx + 1);
    else if (key === "Home") nextIdx = 0;
    else if (key === "End") nextIdx = totalRows - 1;

    focusedRowIndex = nextIdx;
    const obs = nextIdx < measured.length ? measured[nextIdx] : attention[nextIdx - measured.length];
    if (obs) {
      onSelect(obs);
    }
    const target = gridEl?.querySelector<HTMLElement>(`[data-row-index="${nextIdx}"]`);
    target?.focus();
  }

  function handleBlockedToggle() {
    liveAnnouncement = "";
    queueMicrotask(() => {
      liveAnnouncement = t("list.blockedToggleAnnounce");
    });
  }

  function handleMiBChange(event: Event) {
    const input = event.currentTarget as HTMLInputElement;
    const parsed = Number.parseInt(input.value, 10);
    if (Number.isFinite(parsed) && parsed >= 1) {
      onChangeMinFileMiB(parsed);
    } else {
      input.value = String(minFileMiB);
    }
  }
</script>

<svelte:window onclick={handleWindowClick} onkeydown={handleWindowKeydown} />

<div class="area-shell">
  <div class="subbar">
    <div class="breadcrumbs">
      {#if mode === "dumps"}
        <strong>{t("list.dumpsHeading")}</strong>
      {:else if drillStack.length > 0}
        <button
          type="button"
          class="crumb-link"
          title={`${t("list.overviewCrumb")} (⌘[)`}
          onclick={() => onNavigateBreadcrumb(null)}
        >
          {t("list.overviewCrumb")}
        </button>
        {#each drillStack as crumb, index (crumb)}
          <span class="crumb-sep">/</span>
          {#if index < drillStack.length - 1}
            <button
              type="button"
              class="crumb-link mono"
              title={shortenHomePath(crumb, homeDir)}
              onclick={() => onNavigateBreadcrumb(index)}
            >
              {breadcrumbLabel(crumb, homeDir)}
            </button>
          {:else}
            <span class="crumb-current mono" title={crumb}>
              {breadcrumbLabel(crumb, homeDir)}
            </span>
          {/if}
        {/each}
      {/if}

      {#if isScanning || mode === "dumps" || drillStack.length > 0 || hiddenSmallCount > 0 || (showAllBelowMin && minDisplayMiB > 0)}
        <span class="meta-text">
          {#if isScanning}
            {#if mode === "dumps" || drillStack.length > 0}· {/if}
            {#if retryingPath}
              {t("list.resumingArea", { path: shortenHomePath(retryingPath, homeDir) })}
            {:else if progress && progress.total > 0}
              {t("list.measuring", { completed: progress.completed, total: progress.total })}
              {#if progress.elapsedMs > 0}
                <span class="mono"> · {formatElapsed(progress.elapsedMs, locale)}</span>
              {/if}
            {:else if progress && progress.elapsedMs > 0}
              {t("list.scanning")} <span class="mono">{formatElapsed(progress.elapsedMs, locale)}</span>
            {:else}
              {t("list.scanning")}
            {/if}
          {:else if mode === "dumps"}
            · {t("list.filesFound", { count: measured.length })}
          {:else if drillStack.length > 0}
            · {t("list.depthItems", { count: measured.length })}
          {/if}
          {#if hiddenSmallCount > 0}
            {#if isScanning || mode === "dumps" || drillStack.length > 0} · {/if}
            <button type="button" class="crumb-link" onclick={() => (showAllBelowMin = true)}>
              {t("list.showHiddenSmall", { count: hiddenSmallCount, mib: minDisplayMiB })}
            </button>
          {:else if showAllBelowMin && minDisplayMiB > 0}
            {#if isScanning || mode === "dumps" || drillStack.length > 0} · {/if}
            <button type="button" class="crumb-link" onclick={() => (showAllBelowMin = false)}>
              {t("list.hideSmall", { mib: minDisplayMiB })}
            </button>
          {/if}
        </span>
      {/if}
    </div>

    <div class="scan-controls">
      <div class="search-wrap">
        <input
          bind:this={searchInputEl}
          type="search"
          class="search-input"
          placeholder={t("list.searchPlaceholder")}
          aria-label={t("list.searchAria")}
          bind:value={searchQuery}
        />
      </div>

      {#if mode === "overview" && drillStack.length > 0}
        <div class="large-files-toggle">
          <Checkbox
            checked={includeLargeFiles}
            ariaLabel={t("list.largeFilesCheckboxAria")}
            onchange={onToggleLargeFiles}
          />
          <span class="lf-label">{t("list.largeFilesLabel")} ≥</span>
          <input
            class="mib-input mono"
            type="number"
            min="1"
            max="102400"
            step="10"
            value={minFileMiB}
            onchange={handleMiBChange}
            aria-label={t("list.largeFilesAria")}
          />
          <span>MiB</span>
        </div>
      {/if}

      {#if mode === "overview"}
        <select
          class="age-select"
          aria-label={t("list.ageFilterAria")}
          value={minAgeDays}
          onchange={(e) => (minAgeDays = Number.parseInt(e.currentTarget.value, 10) || 0)}
        >
          <option value={0}>{t("list.ageAll")}</option>
          <option value={7}>{t("list.ageDays", { days: 7 })}</option>
          <option value={30}>{t("list.ageDays", { days: 30 })}</option>
          <option value={90}>{t("list.ageDays", { days: 90 })}</option>
        </select>
      {/if}

      <div class="legend-anchor" bind:this={legendAnchorEl}>
        <button
          bind:this={legendBtnEl}
          type="button"
          class="legend-btn"
          aria-expanded={showLegend}
          aria-haspopup="dialog"
          aria-label={t("list.legendAria")}
          title={t("list.legendAria")}
          onclick={toggleLegend}
        >
          <span class="legend-icon" aria-hidden="true">?</span>
          <span>{t("list.legendButton")}</span>
        </button>

        {#if showLegend}
          <div
            bind:this={legendPopoverEl}
            class="legend-popover"
            role="dialog"
            aria-label={t("list.legendDialogAria")}
            tabindex="-1"
            style:top={`${legendPos.top}px`}
            style:left={`${legendPos.left}px`}
            onkeydown={handleLegendKeydown}
          >
            <div class="legend-header">
              <div class="legend-title">{t("list.legendTitle")}</div>
              <button
                bind:this={legendCloseEl}
                type="button"
                class="legend-close"
                aria-label={t("list.legendCloseAria")}
                onclick={closeLegend}
              >
                <svg width="12" height="12" viewBox="0 0 12 12" fill="none" aria-hidden="true">
                  <path d="M2.5 2.5L9.5 9.5M9.5 2.5L2.5 9.5" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" />
                </svg>
              </button>
            </div>
            <div class="legend-item">
              <span class="legend-swatch blue" aria-hidden="true">
                <svg width="9" height="9" viewBox="0 0 10 10" fill="none">
                  <path d="M2 5.2L4.1 7.3L8.2 2.8" stroke="#FFFFFF" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
                </svg>
              </span>
              <div>
                <strong>{t("list.legendBlueTitle")}</strong>
                <p>{t("list.legendBlueDesc")}</p>
              </div>
            </div>
            <div class="legend-item">
              <span class="legend-swatch folder" aria-hidden="true">
                <svg width="12" height="12" viewBox="0 0 14 14" fill="none">
                  <path d="M1.8 3.6C1.8 3.05 2.25 2.6 2.8 2.6H5.3L6.6 4.1H11.2C11.75 4.1 12.2 4.55 12.2 5.1V10.4C12.2 10.95 11.75 11.4 11.2 11.4H2.8C2.25 11.4 1.8 10.95 1.8 10.4V3.6Z" stroke="currentColor" stroke-width="1.3" />
                </svg>
              </span>
              <div>
                <strong>{t("list.legendFolderTitle")}</strong>
                <p>{t("list.legendFolderDesc")}</p>
              </div>
            </div>
            <div class="legend-item">
              <span class="legend-swatch amber-icon" aria-hidden="true">
                <svg width="12" height="12" viewBox="0 0 14 14" fill="none">
                  <path d="M2.2 3.2L5.6 6.6L2.2 10M6.8 10.5H11.8" stroke="currentColor" stroke-width="1.35" stroke-linecap="round" stroke-linejoin="round" />
                </svg>
              </span>
              <div>
                <strong>{t("list.legendAmberTitle")}</strong>
                <p>{t("list.legendAmberDesc")}</p>
              </div>
            </div>
            <div class="legend-item">
              <span class="legend-swatch gray-icon" aria-hidden="true">
                <svg width="12" height="12" viewBox="0 0 14 14" fill="none">
                  <path d="M4.2 6.2V4.7C4.2 3.15 5.45 1.9 7 1.9C8.55 1.9 9.8 3.15 9.8 4.7V6.2M3.3 6.2H10.7C11.14 6.2 11.5 6.56 11.5 7V11.3C11.5 11.74 11.14 12.1 10.7 12.1H3.3C2.86 12.1 2.5 11.74 2.5 11.3V7C2.5 6.56 2.86 6.2 3.3 6.2Z" stroke="currentColor" stroke-width="1.25" stroke-linecap="round" stroke-linejoin="round" />
                </svg>
              </span>
              <div>
                <strong>{t("list.legendGrayTitle")}</strong>
                <p>{t("list.legendGrayDesc")}</p>
              </div>
            </div>
            <div class="legend-item">
              <span class="legend-swatch red" aria-hidden="true">
                <svg width="9" height="9" viewBox="0 0 14 14" fill="none">
                  <path d="M4.2 6.2V4.7C4.2 3.15 5.45 1.9 7 1.9C8.55 1.9 9.8 3.15 9.8 4.7V6.2M3.3 6.2H10.7C11.14 6.2 11.5 6.56 11.5 7V11.3C11.5 11.74 11.14 12.1 10.7 12.1H3.3C2.86 12.1 2.5 11.74 2.5 11.3V7C2.5 6.56 2.86 6.2 3.3 6.2Z" stroke="#FFFFFF" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round" />
                </svg>
              </span>
              <div>
                <strong>{t("list.legendRedTitle")}</strong>
                <p>{t("list.legendRedDesc")}</p>
              </div>
            </div>
          </div>
        {/if}
      </div>
    </div>
  </div>

  {#if staleAfterRestore && mode === "overview" && drillStack.length === 0}
    <div class="stale-restore-banner">
      <NoticeCallout tone="neutral" role="status">
        <span>{t("list.staleAfterRestore")}</span>
        {#snippet actions()}
          {#if onRescan}
            <Button variant="subtle" onclick={onRescan}>
              {t("topbar.rescan")}
            </Button>
          {/if}
        {/snippet}
      </NoticeCallout>
    </div>
  {/if}

  {#if hasActiveFilterEmpty && attention.length > 0}
    <div class="filter-empty-banner" role="status">
      <div class="filter-empty-copy">
        {#if searchQuery.trim()}
          <span>{t("history.noFilterMatches")}</span>
        {:else if hiddenRecentCount > 0}
          <span>{t("list.allNewerThanAgeTitle", { count: hiddenRecentCount, days: minAgeDays })}</span>
        {:else}
          <span>{t("list.allBelowMinTitle", { count: hiddenSmallCount, mib: minDisplayMiB })}</span>
        {/if}
      </div>
      {#if searchQuery.trim()}
        <Button variant="secondary" onclick={() => (searchQuery = "")}>
          {t("list.searchClear")}
        </Button>
      {:else if hiddenRecentCount > 0}
        <Button variant="secondary" onclick={() => (minAgeDays = 0)}>
          {t("list.clearAgeFilter")}
        </Button>
      {:else}
        <Button variant="secondary" onclick={() => (showAllBelowMin = true)}>
          {t("list.showAll", { count: hiddenSmallCount })}
        </Button>
      {/if}
    </div>
  {/if}

  {#if observations.length === 0}
    <div class="rows-empty-wrap">
      <div class="empty-state">
        {#if isScanning}
          <p class="empty-title">
            {mode === "dumps" ? t("list.emptyScanningDumps") : t("list.emptyScanningAreas")}
          </p>
          <p class="empty-sub">{t("list.emptyScanningSub")}</p>
        {:else if mode === "dumps"}
          <p class="empty-title">{t("list.emptyDumpsTitle")}</p>
          <p class="empty-sub">{t("list.emptyDumpsSub")}</p>
        {:else if drillStack.length > 0}
          <p class="empty-title">{t("list.emptyFolderTitle")}</p>
          <p class="empty-sub">{t("list.emptyFolderSub")}</p>
        {:else}
          <p class="empty-title">{t("list.emptyDefaultTitle")}</p>
          <p class="empty-sub">{t("list.emptyDefaultSub")}</p>
        {/if}
      </div>
    </div>
  {:else if hasActiveFilterEmpty && attention.length === 0}
    <div class="rows-empty-wrap">
      {#if searchQuery.trim()}
        <div class="empty-state">
          <p class="empty-title">{t("history.noFilterMatches")}</p>
          <div class="empty-action">
            <Button variant="secondary" onclick={() => (searchQuery = "")}>
              {t("list.searchClear")}
            </Button>
          </div>
        </div>
      {:else if hiddenRecentCount > 0}
        <div class="empty-state">
          <p class="empty-title">
            {t("list.allNewerThanAgeTitle", { count: hiddenRecentCount, days: minAgeDays })}
          </p>
          <p class="empty-sub">{t("list.allNewerThanAgeSub")}</p>
          <div class="empty-action">
            <Button variant="secondary" onclick={() => (minAgeDays = 0)}>
              {t("list.clearAgeFilter")}
            </Button>
          </div>
        </div>
      {:else}
        <div class="empty-state">
          <p class="empty-title">
            {t("list.allBelowMinTitle", { count: hiddenSmallCount, mib: minDisplayMiB })}
          </p>
          <p class="empty-sub">{t("list.allBelowMinSub")}</p>
          <div class="empty-action">
            <Button variant="secondary" onclick={() => (showAllBelowMin = true)}>
              {t("list.showAll", { count: hiddenSmallCount })}
            </Button>
          </div>
        </div>
      {/if}
    </div>
  {:else}
    <div bind:this={gridEl} class="area-grid" role="grid" aria-label={t("list.listboxAria")}>
      <div class="list-header" role="rowgroup">
        <div class="list-header-row" role="row">
          <div role="columnheader" class="col-check-head">
            <span class="sr-only">{t("list.colSelection")}</span>
            {#if eligibleMeasured.length > 0 && onToggleCheckAll}
              <Checkbox
                checked={allEligibleChecked}
                indeterminate={someEligibleChecked}
                ariaLabel={t("list.selectAllAria")}
                onchange={(checked) =>
                  onToggleCheckAll(
                    eligibleMeasured.map((o) => o.path),
                    checked
                  )}
              />
            {/if}
          </div>
          <div
            role="columnheader"
            class="col-sort-head align-right"
            aria-sort={sortKey === "allocated" ? (sortDir === "asc" ? "ascending" : "descending") : "none"}
          >
            <button
              type="button"
              class="sort-btn align-right"
              aria-label={t("list.sortAllocatedAria")}
              onclick={() => toggleSort("allocated")}
            >
              <span>{t("list.colAllocated")}</span>
              {#if sortKey === "allocated"}
                <svg class="sort-caret" width="10" height="10" viewBox="0 0 10 10" fill="none" aria-hidden="true">
                  <path d={sortDir === "desc" ? "M2.5 3.8L5 6.3L7.5 3.8" : "M2.5 6.2L5 3.7L7.5 6.2"} stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round" />
                </svg>
              {/if}
            </button>
          </div>
          <div
            role="columnheader"
            class="col-sort-head"
            aria-sort={sortKey === "path" ? (sortDir === "asc" ? "ascending" : "descending") : "none"}
          >
            <button
              type="button"
              class="sort-btn"
              aria-label={t("list.sortPathAria")}
              onclick={() => toggleSort("path")}
            >
              <span>{t("list.colPath")}</span>
              {#if sortKey === "path"}
                <svg class="sort-caret" width="10" height="10" viewBox="0 0 10 10" fill="none" aria-hidden="true">
                  <path d={sortDir === "desc" ? "M2.5 3.8L5 6.3L7.5 3.8" : "M2.5 6.2L5 3.7L7.5 6.2"} stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round" />
                </svg>
              {/if}
            </button>
          </div>
          <div
            role="columnheader"
            class="col-sort-head align-right"
            aria-sort={sortKey === "action" ? (sortDir === "asc" ? "ascending" : "descending") : "none"}
          >
            <button
              type="button"
              class="sort-btn align-right"
              aria-label={t("list.sortActionAria")}
              onclick={() => toggleSort("action")}
            >
              <span>{t("list.colAction")}</span>
              {#if sortKey === "action"}
                <svg class="sort-caret" width="10" height="10" viewBox="0 0 10 10" fill="none" aria-hidden="true">
                  <path d={sortDir === "desc" ? "M2.5 3.8L5 6.3L7.5 3.8" : "M2.5 6.2L5 3.7L7.5 6.2"} stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round" />
                </svg>
              {/if}
            </button>
          </div>
        </div>
      </div>

      <div class="rows" role="rowgroup">
        {#each measured as obs, idx (obs.path)}
          {@const pct = barWidth(obs)}
          {@const isSelected = selectedPath === obs.path}
          {@const critical = isCriticalProtected(obs)}
          {@const ind = resolveIndicator(obs, critical)}
          <StorageRow
            title={displayLabel(obs)}
            titleTooltip={obs.path}
            subtitle={rowSubtext(obs)}
            sizeText={formatBinaryBytes(obs.allocatedBytes, locale)}
            sizeSubtext={hasSharedApfsBlocks(obs)
              ? t("list.reclaimableShort", { size: formatBinaryBytes(obs.privateBytes, locale) })
              : undefined}
            sizeSubtextTitle={hasSharedApfsBlocks(obs) ? t("list.reclaimableTitle") : undefined}
            barPercent={pct}
            barTone={critical
              ? "danger"
              : obs.actionMode !== "quarantine" || !obs.eligible
                ? "muted"
                : "primary"}
            eligible={obs.eligible}
            indicator={ind.indicator}
            indicatorTitle={ind.title}
            checked={checkedPaths.has(obs.path)}
            checkboxAriaLabel={t("list.selectAria", { label: displayLabel(obs) })}
            selected={isSelected}
            rowIndex={idx}
            tabIndex={focusedRowIndex === idx ? 0 : -1}
            onSelect={() => {
              focusedRowIndex = idx;
              onSelect(obs);
            }}
            onDoubleClick={obs.canDrill ? () => onDrill(obs.path) : undefined}
            onActivate={!obs.canDrill ? () => onActivateRow?.(obs) : undefined}
            onToggleCheck={(next) => onToggleCheck(obs.path, next)}
            onNavigate={(key) => handleNavigateRow(idx, key)}
            onBlockedToggle={handleBlockedToggle}
          >
            {#snippet trailing()}
              {#if obs.canDrill}
                <Button
                  variant="subtle"
                  tabIndex={focusedRowIndex === idx ? 0 : -1}
                  onclick={(e) => {
                    e.stopPropagation();
                    onDrill(obs.path);
                  }}
                >
                  {t("list.btnOpen")}
                </Button>
              {:else if critical}
                <ModeBadge
                  tone="protected"
                  label={t("list.tagDoNotDelete")}
                  title={t("list.tagDoNotDeleteTitle")}
                />
              {:else if obs.actionMode === "quarantine" && obs.eligible}
                <ModeBadge tone="reversible" label={t("list.tagReversible")} />
              {:else if obs.actionMode === "guided"}
                <ModeBadge tone="guided" label={t("list.tagGuided")} />
              {:else}
                <ModeBadge tone="neutral" label={t("list.tagReadOnly")} />
              {/if}
            {/snippet}
          </StorageRow>
        {/each}

        {#if attention.length > 0}
          <div class="section-divider-row" role="row">
            <div class="section-divider" role="gridcell" aria-colspan="4">
              {t("list.attentionDivider", { count: attention.length })}
            </div>
          </div>

          {#each attention as obs, aIdx (obs.path)}
            {@const rowIdx = measured.length + aIdx}
            {@const isSelected = selectedPath === obs.path}
            {@const isRetrying = retryingPath === obs.path}
            <StorageRow
              title={displayLabel(obs)}
              titleTooltip={obs.path}
              subtitle={attentionSubtext(obs)}
              sizeText={formatStatusShort(obs.status, locale)}
              sizeWarn={true}
              eligible={false}
              indicator={obs.status === "permission_denied" ? "lock" : "none"}
              indicatorTitle={obs.status === "permission_denied" ? t("list.tagFullDiskAccess") : undefined}
              selected={isSelected}
              rowIndex={rowIdx}
              tabIndex={focusedRowIndex === rowIdx ? 0 : -1}
              onSelect={() => {
                focusedRowIndex = rowIdx;
                onSelect(obs);
              }}
              onNavigate={(key) => handleNavigateRow(rowIdx, key)}
              onBlockedToggle={handleBlockedToggle}
            >
              {#snippet trailing()}
                {#if obs.status === "timeout" || obs.status === "not_scanned" || obs.status === "cancelled"}
                  <Button
                    variant="subtle"
                    tabIndex={focusedRowIndex === rowIdx ? 0 : -1}
                    disabled={isRetrying}
                    onclick={(e) => {
                      e.stopPropagation();
                      onRetry(obs.path, 120);
                    }}
                  >
                    {isRetrying ? t("list.btnResuming") : t("list.btnResume")}
                  </Button>
                {:else if obs.status === "permission_denied"}
                  <ModeBadge tone="guided" label={t("list.tagFullDiskAccess")} />
                {/if}
              {/snippet}
            </StorageRow>
          {/each}
        {/if}
      </div>
    </div>
  {/if}

  <div class="sr-only" aria-live="polite">{liveAnnouncement}</div>

  <div class="list-footer">
    {#if checkedSummary.count === 0}
      <span>
        {t("list.footerEmpty")}
        {#if hiddenCheckedCount > 0}
          <span class="hidden-sel-note"> · {t("list.hiddenSelectedNote", { count: hiddenCheckedCount })}</span>
        {/if}
      </span>
      {#if hiddenCheckedCount > 0}
        <Button variant="subtle" disabled={stagingBusy} onclick={onClearChecks}>
          {t("list.btnClear")}
        </Button>
      {:else}
        <span class="mono footer-note">{t("list.footerNote")}</span>
      {/if}
    {:else}
      <span class="mono footer-selected">
        {t("list.footerSelected", {
          count: checkedSummary.count,
          size: formatBinaryBytes(checkedSummary.bytes, locale)
        })}
        {#if hiddenCheckedCount > 0}
          <span class="hidden-sel-note"> · {t("list.hiddenSelectedNote", { count: hiddenCheckedCount })}</span>
        {/if}
      </span>
      <div class="footer-actions">
        <Button variant="subtle" disabled={stagingBusy} onclick={onClearChecks}>
          {hiddenCheckedCount > 0
            ? t("list.btnClearAll", { count: checkedPaths.size })
            : t("list.btnClear")}
        </Button>
        <Button
          variant="primary"
          class="stage-cta"
          disabled={stagingBusy}
          onclick={() => onBulkStage(checkedSummary.paths)}
        >
          {stagingBusy
            ? t("list.btnStaging")
            : hiddenCheckedCount > 0
              ? t("list.btnStageVisible", { count: checkedSummary.count })
              : t("list.btnStage")}
        </Button>
      </div>
    {/if}
  </div>
</div>

<style>
  .area-shell {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    height: 100%;
    background: var(--color-surface);
  }

  .subbar {
    padding: 7px 14px;
    border-bottom: 1px solid var(--color-border);
    background: var(--color-bg);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
    flex-shrink: 0;
  }

  .breadcrumbs {
    display: flex;
    align-items: center;
    gap: 5px;
    font-size: var(--text-xs);
    color: var(--color-text);
    min-width: 0;
    flex-wrap: wrap;
  }

  .crumb-link {
    border: 0;
    background: transparent;
    color: var(--color-primary-text);
    font: inherit;
    padding: 0;
    cursor: pointer;
  }

  .crumb-link:hover {
    text-decoration: underline;
    text-underline-offset: 2px;
  }

  .crumb-sep {
    color: var(--color-text-tertiary);
  }

  .crumb-current {
    color: var(--color-text);
    font-weight: var(--font-weight-semibold);
  }

  .meta-text {
    color: var(--color-text-tertiary);
  }

  .scan-controls {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
  }

  .search-wrap {
    display: flex;
    align-items: center;
  }

  .search-input {
    width: 148px;
    height: 26px;
    padding: 0 8px;
    border-radius: var(--radius-md);
    border: 1px solid var(--color-border);
    background: var(--color-surface);
    color: var(--color-text);
    font-family: var(--font-ui);
    font-size: var(--text-xs);
  }

  .search-input::placeholder {
    color: var(--color-text-tertiary);
  }

  .search-input:focus-visible {
    outline: 2px solid var(--color-primary-text);
    outline-offset: 1px;
  }

  .large-files-toggle {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    color: var(--color-text-secondary);
  }

  .mib-input {
    width: 56px;
    font-size: var(--text-xs);
    padding: 2px 6px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--color-border-strong);
    background: var(--color-surface);
    color: var(--color-text);
    text-align: right;
  }

  .age-select {
    font-family: var(--font-ui);
    font-size: var(--text-xs);
    height: 26px;
    padding: 0 8px;
    border-radius: var(--radius-md);
    border: 1px solid var(--color-border);
    background: var(--color-surface);
    color: var(--color-text-secondary);
    cursor: pointer;
  }

  .age-select:hover {
    border-color: var(--color-border-strong);
    color: var(--color-text);
  }

  .legend-anchor {
    position: relative;
  }

  .legend-btn {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 26px;
    padding: 0 9px;
    border-radius: var(--radius-md);
    border: 1px solid var(--color-border);
    background: var(--color-surface);
    color: var(--color-text-secondary);
    font-family: var(--font-ui);
    font-size: var(--text-xs);
    font-weight: var(--font-weight-medium);
    cursor: pointer;
    white-space: nowrap;
  }

  .legend-btn:hover {
    background: var(--color-subtle);
    color: var(--color-text);
  }

  .legend-icon {
    width: 15px;
    height: 15px;
    border-radius: 999px;
    border: 1px solid var(--color-border-strong);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    font-size: var(--text-xs);
    font-weight: var(--font-weight-semibold);
    line-height: 1;
  }

  .legend-popover {
    position: fixed;
    z-index: 45;
    width: 304px;
    max-height: calc(100vh - 24px);
    overflow-y: auto;
    padding: 12px 14px;
    border-radius: var(--radius-lg);
    background: var(--color-surface);
    box-shadow: var(--shadow-overlay);
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .legend-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }

  .legend-close {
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

  .legend-close:hover {
    background: var(--color-subtle);
    color: var(--color-text);
  }

  .legend-title {
    font-size: var(--text-xs);
    font-weight: var(--font-weight-semibold);
    color: var(--color-text);
  }

  .legend-item {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    font-size: var(--text-xs);
  }

  .legend-item strong {
    display: block;
    color: var(--color-text);
    font-weight: var(--font-weight-semibold);
  }

  .legend-item p {
    margin: 2px 0 0;
    color: var(--color-text-secondary);
    line-height: var(--leading-normal);
  }

  .legend-swatch {
    width: 12px;
    height: 12px;
    border-radius: 3px;
    margin-top: 3px;
    flex-shrink: 0;
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }

  .legend-swatch.blue {
    background: var(--color-primary-text);
  }

  .legend-swatch.folder,
  .legend-swatch.gray-icon {
    color: var(--color-text-secondary);
  }

  .legend-swatch.amber-icon {
    color: var(--color-warn);
  }

  .legend-swatch.red {
    background: var(--color-danger);
  }

  .stale-restore-banner {
    padding: 8px 14px;
    border-bottom: 1px solid var(--color-border);
    background: var(--color-bg);
    flex-shrink: 0;
  }

  .filter-empty-banner {
    padding: 8px 14px;
    border-bottom: 1px solid var(--color-border);
    background: var(--color-bg);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
    flex-shrink: 0;
  }

  .filter-empty-copy {
    min-width: 0;
  }

  .rows-empty-wrap {
    flex: 1;
    overflow-y: auto;
    min-height: 0;
  }

  .area-grid {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }

  .list-header {
    flex-shrink: 0;
  }

  .list-header-row {
    display: grid;
    grid-template-columns: 24px 96px minmax(0, 1fr) auto;
    gap: 10px;
    align-items: center;
    height: 32px;
    padding: 0 14px;
    border-bottom: 1px solid var(--color-border);
    background: var(--color-bg);
    font-size: var(--text-xs);
    font-weight: var(--font-weight-medium);
    color: var(--color-text-tertiary);
  }

  .col-check-head {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 24px;
  }

  .col-sort-head {
    display: flex;
    align-items: center;
    min-width: 0;
  }

  .col-sort-head.align-right {
    justify-content: flex-end;
  }

  .sort-btn {
    border: 0;
    background: transparent;
    color: inherit;
    font: inherit;
    min-height: 24px;
    padding: 0;
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    text-align: left;
  }

  .sort-btn:hover {
    color: var(--color-text);
  }

  .sort-btn.align-right {
    justify-content: flex-end;
    text-align: right;
  }

  .sort-caret {
    font-size: var(--text-xs);
    color: var(--color-primary-text);
  }

  .rows {
    flex: 1;
    overflow-y: auto;
    min-height: 0;
  }

  .section-divider {
    padding: 8px 14px;
    background: var(--color-bg);
    border-bottom: 1px solid var(--color-border);
    font-size: var(--text-xs);
    font-weight: var(--font-weight-semibold);
    color: var(--color-warn);
  }

  .empty-state {
    padding: 48px 24px;
    text-align: center;
    max-width: 440px;
    margin: 0 auto;
  }

  .empty-title {
    margin: 0 0 6px;
    font-size: var(--text-md);
    font-weight: var(--font-weight-semibold);
    color: var(--color-text);
  }

  .empty-sub {
    margin: 0;
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
  }

  .empty-action {
    margin-top: 12px;
  }

  .list-footer {
    min-height: 50px;
    padding: 8px 14px;
    border-top: 1px solid var(--color-border);
    background: var(--color-bg);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
    flex-shrink: 0;
  }

  .list-footer > span {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    flex: 1;
  }

  .footer-note {
    color: var(--color-text-tertiary);
    text-align: right;
    flex: 0 1 auto;
  }

  .footer-selected {
    color: var(--color-text);
    font-weight: var(--font-weight-medium);
  }

  .hidden-sel-note {
    color: var(--color-warn);
    font-weight: var(--font-weight-medium);
  }

  .footer-actions {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-shrink: 0;
  }

  .footer-actions :global(.stage-cta) {
    min-width: 112px;
  }

  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    padding: 0;
    margin: -1px;
    overflow: hidden;
    clip: rect(0, 0, 0, 0);
    white-space: nowrap;
    border: 0;
  }
</style>
