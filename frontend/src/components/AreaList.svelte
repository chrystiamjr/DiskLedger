<script lang="ts">
  import {
    filterByMinAgeDays,
    filterByMinDisplayMiB,
    formatAgeDays,
    formatBinaryBytes,
    formatElapsed,
    formatObservationHint,
    formatStatusShort,
    hasSharedApfsBlocks,
    splitObservations
  } from "../lib/format";
  import { isCriticalProtected } from "../lib/notices";
  import { breadcrumbLabel, pruneOverlappingPaths, shortenHomePath } from "../lib/paths";
  import { translate, type MessageKey } from "../lib/i18n";
  import type { Locale, Observation, ProgressEvent, ReportFormat } from "../lib/types";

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
    snapshotCount: number;
    snapshotsOpen: boolean;
    canExport: boolean;
    exporting: boolean;
    onSelect: (obs: Observation) => void;
    onToggleCheck: (path: string, checked: boolean) => void;
    onClearChecks: () => void;
    onDrill: (path: string) => void;
    onNavigateBreadcrumb: (index: number | null) => void;
    onRetry: (path: string, budgetSeconds: number) => void;
    onBulkStage: (paths: string[]) => void;
    onToggleLargeFiles: (enabled: boolean) => void;
    onChangeMinFileMiB: (mib: number) => void;
    onToggleSnapshots: () => void;
    onExport: (format: ReportFormat) => void;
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
    snapshotCount,
    snapshotsOpen,
    canExport,
    exporting,
    onSelect,
    onToggleCheck,
    onClearChecks,
    onDrill,
    onNavigateBreadcrumb,
    onRetry,
    onBulkStage,
    onToggleLargeFiles,
    onChangeMinFileMiB,
    onToggleSnapshots,
    onExport
  }: Props = $props();

  const t = (key: MessageKey, params?: Record<string, string | number>) =>
    translate(locale, key, params);

  let showAllBelowMin = $state(false);
  let minAgeDays = $state(0);
  let showLegend = $state(false);
  let legendAnchorEl = $state<HTMLDivElement | null>(null);
  let showExportMenu = $state(false);
  let exportAnchorEl = $state<HTMLDivElement | null>(null);
  let exportDisabled = $derived(isScanning || exporting || !canExport);

  $effect(() => {
    if (exportDisabled && showExportMenu) {
      showExportMenu = false;
    }
  });

  function toggleLegend() {
    const next = !showLegend;
    showLegend = next;
    if (next) showExportMenu = false;
  }

  function toggleExportMenu() {
    if (exportDisabled) return;
    const next = !showExportMenu;
    showExportMenu = next;
    if (next) showLegend = false;
  }

  function handleChooseExport(format: ReportFormat) {
    showExportMenu = false;
    if (exportDisabled) return;
    onExport(format);
  }

  function handleWindowClick(event: MouseEvent) {
    const target = event.target instanceof Node ? event.target : null;
    if (showLegend && !(target && legendAnchorEl?.contains(target))) {
      showLegend = false;
    }
    if (showExportMenu && !(target && exportAnchorEl?.contains(target))) {
      showExportMenu = false;
    }
  }

  function handleWindowKeydown(event: KeyboardEvent) {
    if (event.key === "Escape") {
      if (showLegend) showLegend = false;
      if (showExportMenu) showExportMenu = false;
    }
  }
  let grouped = $derived(splitObservations(observations));
  let filteredBySize = $derived(
    showAllBelowMin
      ? { visible: grouped.measured, hiddenCount: 0 }
      : filterByMinDisplayMiB(grouped.measured, minDisplayMiB)
  );
  let filteredByAge = $derived(filterByMinAgeDays(filteredBySize.visible, minAgeDays));
  let measured = $derived(filteredByAge.visible);
  let hiddenSmallCount = $derived(filteredBySize.hiddenCount);
  let hiddenRecentCount = $derived(filteredByAge.hiddenCount);
  let attention = $derived(grouped.attention);

  let maxBytes = $derived.by(() => {
    let max = 1;
    for (const item of measured) {
      if (item.allocatedBytes != null && item.allocatedBytes > max) {
        max = item.allocatedBytes;
      }
    }
    return max;
  });

  let checkedSummary = $derived.by(() => {
    const eligibleChecked = measured.filter((item) => item.eligible && checkedPaths.has(item.path));
    const nonOverlappingList = pruneOverlappingPaths(eligibleChecked.map((item) => item.path));
    const nonOverlapping = new Set(nonOverlappingList);
    let count = 0;
    let bytes = 0;
    for (const item of eligibleChecked) {
      if (nonOverlapping.has(item.path)) {
        count++;
        bytes += item.allocatedBytes ?? 0;
      }
    }
    return { count, bytes, paths: nonOverlappingList };
  });

  function barWidth(obs: Observation): number {
    if (obs.allocatedBytes == null || obs.allocatedBytes <= 0) {
      return 0;
    }
    return Math.max(4, Math.min(100, Math.round((obs.allocatedBytes / maxBytes) * 100)));
  }

  function displayLabel(obs: Observation): string {
    return obs.displayPath || shortenHomePath(obs.path, homeDir);
  }

  function rowSubtext(obs: Observation): string {
    const parts: string[] = [];
    if (obs.app && obs.app !== "—") {
      parts.push(obs.app);
    }
    if (
      mode === "dumps" ||
      obs.category === "possible_dump" ||
      minAgeDays > 0 ||
      obs.hintKey?.startsWith("hint.pkg_") ||
      obs.hintKey?.startsWith("hint.worktree_")
    ) {
      const age = formatAgeDays(obs.modTimeUnix, Date.now(), locale);
      if (age) parts.push(age);
    }
    if (obs.status === "partial") {
      parts.push(t("list.subPartial"));
    } else if (obs.status === "duplicate_hardlink") {
      parts.push(t("list.subHardlink"));
    } else if (obs.status === "skipped_symlink") {
      parts.push(t("list.subSymlink"));
    } else if (obs.status === "skipped_mount") {
      parts.push(t("list.subMount"));
    }
    const localizedHint = formatObservationHint(obs, locale);
    if (localizedHint) {
      parts.push(localizedHint);
    }
    return parts.join(" · ");
  }

  function attentionSubtext(obs: Observation): string {
    if (obs.status === "permission_denied") {
      return t("list.attentionPermission");
    }
    if (obs.status === "timeout") {
      return t("list.attentionTimeout");
    }
    return obs.detail || formatObservationHint(obs, locale) || t("list.attentionFallback");
  }

  function handleRowKeydown(event: KeyboardEvent, obs: Observation) {
    if (event.target !== event.currentTarget) {
      return;
    }
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      onSelect(obs);
    }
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
      {:else if drillStack.length === 0}
        <strong>{t("list.overviewHeading")}</strong>
      {:else}
        <button type="button" class="crumb-link" onclick={() => onNavigateBreadcrumb(null)}>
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
    </div>

    <div class="scan-meta">
      {#if mode === "overview" && drillStack.length > 0}
        <label class="large-files-toggle">
          <input
            type="checkbox"
            checked={includeLargeFiles}
            onchange={(e) => onToggleLargeFiles(e.currentTarget.checked)}
          />
          <span>{t("list.largeFilesPrefix")}</span>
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
          <span>MiB)</span>
        </label>
      {/if}

      <span class="meta-text">
        {#if isScanning}
          {#if retryingPath}
            {t("list.resumingArea", { path: shortenHomePath(retryingPath, homeDir) })}
          {:else if progress && progress.total > 0}
            {t("list.measuring", { completed: progress.completed, total: progress.total })}
            {#if progress.elapsedMs > 0}
              · <span class="mono">{formatElapsed(progress.elapsedMs, locale)}</span>
            {/if}
          {:else if progress && progress.elapsedMs > 0}
            {t("list.scanning")} <span class="mono">{formatElapsed(progress.elapsedMs, locale)}</span>
          {:else}
            {t("list.scanning")}
          {/if}
        {:else if mode === "dumps"}
          {t("list.filesFound", { count: measured.length })}
        {:else if drillStack.length > 0}
          {t("list.depthItems", { count: measured.length })}
        {:else}
          {t("list.areasDone", { done: measured.length, total: measured.length + attention.length })}
        {/if}
        {#if hiddenSmallCount > 0}
          · <button type="button" class="crumb-link" onclick={() => (showAllBelowMin = true)}>
            {t("list.showHiddenSmall", { count: hiddenSmallCount, mib: minDisplayMiB })}
          </button>
        {:else if showAllBelowMin && minDisplayMiB > 0}
          · <button type="button" class="crumb-link" onclick={() => (showAllBelowMin = false)}>
            {t("list.hideSmall", { mib: minDisplayMiB })}
          </button>
        {/if}
      </span>

      {#if mode === "overview"}
        <label class="age-filter">
          <span class="sr-only">{t("list.ageFilterAria")}</span>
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
        </label>
      {/if}

      {#if mode === "overview"}
        <button
          type="button"
          class="snapshot-pill"
          class:has-snapshots={snapshotCount > 0}
          class:active={snapshotsOpen}
          aria-expanded={snapshotsOpen}
          aria-label={t("snapshots.pillAria", { count: snapshotCount })}
          onclick={onToggleSnapshots}
        >
          {t("snapshots.pillLabel", { count: snapshotCount })}
        </button>
      {/if}

      <div class="export-anchor" bind:this={exportAnchorEl}>
        <button
          type="button"
          class="export-btn"
          disabled={exportDisabled}
          aria-expanded={showExportMenu && !exportDisabled}
          aria-haspopup="menu"
          aria-label={t("export.buttonAria")}
          title={t("export.buttonAria")}
          onclick={toggleExportMenu}
        >
          <span>{exporting ? t("export.exporting") : t("export.button")}</span>
          <span class="export-caret" aria-hidden="true">▾</span>
        </button>

        {#if showExportMenu && !exportDisabled}
          <div class="export-popover" role="menu" aria-label={t("export.menuAria")}>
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

      <div class="legend-anchor" bind:this={legendAnchorEl}>
        <button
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
          <div class="legend-popover" role="dialog" aria-label={t("list.legendDialogAria")}>
            <div class="legend-title">{t("list.legendTitle")}</div>
            <div class="legend-item">
              <span class="legend-swatch blue" aria-hidden="true"></span>
              <div>
                <strong>{t("list.legendBlueTitle")}</strong>
                <p>{t("list.legendBlueDesc")}</p>
              </div>
            </div>
            <div class="legend-item">
              <span class="legend-swatch red" aria-hidden="true"></span>
              <div>
                <strong>{t("list.legendRedTitle")}</strong>
                <p>{t("list.legendRedDesc")}</p>
              </div>
            </div>
            <div class="legend-item">
              <span class="legend-swatch gray" aria-hidden="true"></span>
              <div>
                <strong>{t("list.legendGrayTitle")}</strong>
                <p>{t("list.legendGrayDesc")}</p>
              </div>
            </div>
          </div>
        {/if}
      </div>
    </div>
  </div>

  <div class="list-header" aria-hidden="true">
    <span></span>
    <span class="align-right">{t("list.colAllocated")}</span>
    <span>{t("list.colPath")}</span>
    <span class="align-right">{t("list.colAction")}</span>
  </div>

  <div class="rows" role="listbox" aria-label={t("list.listboxAria")}>
    {#if observations.length === 0}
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
    {:else if measured.length === 0 && attention.length === 0 && hiddenRecentCount > 0}
      <div class="empty-state">
        <p class="empty-title">
          {t("list.allNewerThanAgeTitle", { count: hiddenRecentCount, days: minAgeDays })}
        </p>
        <p class="empty-sub">{t("list.allNewerThanAgeSub")}</p>
        <button
          type="button"
          class="btn"
          style="margin-top: 8px"
          onclick={() => (minAgeDays = 0)}
        >
          {t("list.clearAgeFilter")}
        </button>
      </div>
    {:else if measured.length === 0 && attention.length === 0 && hiddenSmallCount > 0}
      <div class="empty-state">
        <p class="empty-title">
          {t("list.allBelowMinTitle", { count: hiddenSmallCount, mib: minDisplayMiB })}
        </p>
        <p class="empty-sub">{t("list.allBelowMinSub")}</p>
        <button
          type="button"
          class="btn"
          style="margin-top: 8px"
          onclick={() => (showAllBelowMin = true)}
        >
          {t("list.showAll", { count: hiddenSmallCount })}
        </button>
      </div>
    {:else}
      {#each measured as obs (obs.path)}
        {@const pct = barWidth(obs)}
        {@const isSelected = selectedPath === obs.path}
        {@const critical = isCriticalProtected(obs)}
        <div
          class="row"
          class:selected={isSelected}
          role="option"
          aria-selected={isSelected}
          tabindex="0"
          onclick={() => onSelect(obs)}
          onkeydown={(e) => handleRowKeydown(e, obs)}
        >
          <div class="row-check">
            {#if obs.eligible}
              <input
                type="checkbox"
                checked={checkedPaths.has(obs.path)}
                aria-label={t("list.selectAria", { label: displayLabel(obs) })}
                onclick={(e) => e.stopPropagation()}
                onchange={(e) => onToggleCheck(obs.path, e.currentTarget.checked)}
              />
            {/if}
          </div>

          <div class="row-size">
            <div>{formatBinaryBytes(obs.allocatedBytes, locale)}</div>
            {#if hasSharedApfsBlocks(obs)}
              <div class="row-private" title={t("list.reclaimableTitle")}>
                {t("list.reclaimableShort", { size: formatBinaryBytes(obs.privateBytes, locale) })}
              </div>
            {/if}
          </div>

          <div class="row-main">
            <div class="row-path" title={obs.path}>{displayLabel(obs)}</div>
            <div class="row-sub" title={rowSubtext(obs)}>{rowSubtext(obs)}</div>
            {#if pct > 0}
              <div class="bar-track" aria-hidden="true">
                <div
                  class="bar-fill"
                  class:critical
                  class:muted={!critical && (obs.actionMode !== "quarantine" || !obs.eligible)}
                  style:width={`${pct}%`}
                ></div>
              </div>
            {/if}
          </div>

          <div class="row-action">
            {#if obs.canDrill}
              {#if critical}
                <span class="tag danger" title={t("list.tagCriticalTitle")}>
                  {t("list.tagCritical")}
                </span>
              {/if}
              <button
                type="button"
                class="btn btn-subtle"
                onclick={(e) => {
                  e.stopPropagation();
                  onDrill(obs.path);
                }}
              >
                {t("list.btnOpen")}
              </button>
            {:else if critical}
              <span class="tag danger" title={t("list.tagDoNotDeleteTitle")}>
                {t("list.tagDoNotDelete")}
              </span>
            {:else if obs.actionMode === "quarantine" && obs.eligible}
              <span class="tag safe">{t("list.tagReversible")}</span>
            {:else if obs.actionMode === "guided"}
              <span class="tag">{t("list.tagGuided")}</span>
            {:else}
              <span class="tag">{t("list.tagReadOnly")}</span>
            {/if}
          </div>
        </div>
      {/each}

      {#if attention.length > 0}
        <div class="section-divider">
          <span>{t("list.attentionDivider", { count: attention.length })}</span>
        </div>

        {#each attention as obs (obs.path)}
          {@const isSelected = selectedPath === obs.path}
          {@const isRetrying = retryingPath === obs.path}
          <div
            class="row"
            class:selected={isSelected}
            role="option"
            aria-selected={isSelected}
            tabindex="0"
            onclick={() => onSelect(obs)}
            onkeydown={(e) => handleRowKeydown(e, obs)}
          >
            <div class="row-check"></div>

            <div class="row-size warn-text">{formatStatusShort(obs.status, locale)}</div>

            <div class="row-main">
              <div class="row-path" title={obs.path}>{displayLabel(obs)}</div>
              <div class="row-sub" title={attentionSubtext(obs)}>{attentionSubtext(obs)}</div>
            </div>

            <div class="row-action">
              {#if obs.status === "timeout" || obs.status === "not_scanned" || obs.status === "cancelled"}
                <button
                  type="button"
                  class="btn btn-subtle"
                  disabled={isRetrying}
                  onclick={(e) => {
                    e.stopPropagation();
                    onRetry(obs.path, 120);
                  }}
                >
                  {isRetrying ? t("list.btnResuming") : t("list.btnResume")}
                </button>
              {:else if obs.status === "permission_denied"}
                <span class="tag warn">{t("list.tagFullDiskAccess")}</span>
              {/if}
            </div>
          </div>
        {/each}
      {/if}
    {/if}
  </div>

  <div class="list-footer">
    {#if checkedSummary.count === 0}
      <span>{t("list.footerEmpty")}</span>
      <span class="mono footer-note">{t("list.footerNote")}</span>
    {:else}
      <span>
        {t("list.footerSelected", {
          count: checkedSummary.count,
          size: formatBinaryBytes(checkedSummary.bytes, locale)
        })}
      </span>
      <div class="footer-actions">
        <button type="button" class="btn btn-subtle" disabled={stagingBusy} onclick={onClearChecks}>
          {t("list.btnClear")}
        </button>
        <button
          type="button"
          class="btn btn-primary"
          disabled={stagingBusy}
          onclick={() => onBulkStage(checkedSummary.paths)}
        >
          {stagingBusy ? t("list.btnStaging") : t("list.btnStage")}
        </button>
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
    background: var(--surface);
  }

  .subbar {
    padding: 8px 14px;
    background: var(--surface);
    border-bottom: 1px solid var(--border);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    min-height: 38px;
    flex-shrink: 0;
    flex-wrap: wrap;
  }

  .breadcrumbs {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    color: var(--text-secondary);
    min-width: 0;
    flex-wrap: wrap;
  }

  .breadcrumbs strong {
    color: var(--text-primary);
    font-weight: 600;
  }

  .crumb-link {
    border: 0;
    background: transparent;
    color: var(--accent);
    font-family: inherit;
    font-size: 12px;
    padding: 0;
    cursor: pointer;
  }

  .crumb-link:hover {
    text-decoration: underline;
  }

  .crumb-sep {
    color: var(--text-tertiary);
  }

  .crumb-current {
    color: var(--text-primary);
    font-weight: 500;
    max-width: 340px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .scan-meta {
    font-size: 11.5px;
    color: var(--text-secondary);
    display: flex;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
  }

  .meta-text {
    white-space: nowrap;
  }

  .age-filter {
    display: inline-flex;
    align-items: center;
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

  .age-select {
    font-family: var(--font-ui);
    font-size: 11px;
    font-weight: 500;
    padding: 2px 8px;
    border-radius: 99px;
    border: 1px solid var(--border-strong);
    background: var(--surface);
    color: var(--text-secondary);
    cursor: pointer;
  }

  .age-select:hover {
    color: var(--text-primary);
    background: var(--row-hover);
  }

  .snapshot-pill {
    display: inline-flex;
    align-items: center;
    padding: 2px 9px;
    border-radius: 99px;
    border: 1px solid var(--border-strong);
    background: var(--surface);
    color: var(--text-secondary);
    font-family: var(--font-ui);
    font-size: 11px;
    font-weight: 500;
    cursor: pointer;
    white-space: nowrap;
  }

  .snapshot-pill:hover {
    color: var(--text-primary);
    background: var(--row-hover);
  }

  .snapshot-pill.has-snapshots {
    color: var(--warn);
    background: var(--warn-bg);
    border-color: var(--warn-border);
  }

  .snapshot-pill.has-snapshots:hover {
    filter: brightness(0.97);
  }

  .snapshot-pill.active {
    box-shadow: inset 0 0 0 1px currentColor;
  }

  .export-anchor {
    position: relative;
    display: inline-flex;
    align-items: center;
  }

  .export-btn {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 2px 9px;
    border-radius: 99px;
    border: 1px solid var(--border-strong);
    background: var(--surface);
    color: var(--text-secondary);
    font-family: var(--font-ui);
    font-size: 11px;
    font-weight: 500;
    cursor: pointer;
    white-space: nowrap;
  }

  .export-btn:hover:not(:disabled) {
    color: var(--text-primary);
    background: var(--row-hover);
  }

  .export-btn:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }

  .export-caret {
    font-size: 9px;
    line-height: 1;
  }

  .export-popover {
    position: absolute;
    top: calc(100% + 6px);
    right: 0;
    width: 264px;
    padding: 6px;
    border-radius: 8px;
    border: 1px solid var(--border-strong);
    background: var(--surface);
    box-shadow: 0 10px 28px rgba(0, 0, 0, 0.22);
    z-index: 30;
    display: flex;
    flex-direction: column;
    gap: 2px;
    text-align: left;
  }

  .export-option {
    width: 100%;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
    padding: 8px 9px;
    border: 0;
    border-radius: 6px;
    background: transparent;
    color: var(--text-primary);
    font-family: var(--font-ui);
    text-align: left;
    cursor: pointer;
  }

  .export-option:hover {
    background: var(--row-hover);
  }

  .export-option:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }

  .export-option strong {
    font-size: 11.5px;
    font-weight: 600;
    color: var(--text-primary);
  }

  .export-option span {
    font-size: 11px;
    line-height: 1.35;
    color: var(--text-secondary);
  }

  .legend-anchor {
    position: relative;
    display: inline-flex;
    align-items: center;
  }

  .legend-btn {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 2px 8px 2px 5px;
    border-radius: 99px;
    border: 1px solid var(--border-strong);
    background: var(--surface);
    color: var(--text-secondary);
    font-family: var(--font-ui);
    font-size: 11px;
    font-weight: 500;
    cursor: pointer;
  }

  .legend-btn:hover {
    color: var(--text-primary);
    background: var(--row-hover);
  }

  .legend-icon {
    width: 14px;
    height: 14px;
    border-radius: 50%;
    border: 1px solid var(--border-strong);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    font-size: 10px;
    font-weight: 600;
    line-height: 1;
  }

  .legend-popover {
    position: absolute;
    top: calc(100% + 6px);
    right: 0;
    width: 312px;
    padding: 12px 13px;
    border-radius: 8px;
    border: 1px solid var(--border-strong);
    background: var(--surface);
    box-shadow: 0 10px 28px rgba(0, 0, 0, 0.22);
    z-index: 30;
    display: flex;
    flex-direction: column;
    gap: 10px;
    text-align: left;
  }

  .legend-title {
    font-size: 11.5px;
    font-weight: 600;
    color: var(--text-primary);
  }

  .legend-item {
    display: flex;
    align-items: flex-start;
    gap: 9px;
  }

  .legend-item strong {
    display: block;
    font-size: 11.5px;
    color: var(--text-primary);
    margin-bottom: 2px;
  }

  .legend-item p {
    margin: 0;
    font-size: 11px;
    line-height: 1.4;
    color: var(--text-secondary);
  }

  .legend-swatch {
    width: 16px;
    height: 5px;
    border-radius: 3px;
    margin-top: 5px;
    flex-shrink: 0;
  }

  .legend-swatch.blue {
    background: var(--accent);
  }

  .legend-swatch.red {
    background: var(--danger);
  }

  .legend-swatch.gray {
    background: var(--text-tertiary);
  }

  .large-files-toggle {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: 11.5px;
    color: var(--text-primary);
    cursor: pointer;
  }

  .mib-input {
    width: 62px;
    padding: 2px 5px;
    font-size: 11.5px;
    border: 1px solid var(--border-strong);
    border-radius: 4px;
    background: var(--surface-subtle);
    color: var(--text-primary);
    text-align: right;
  }

  .list-header {
    display: grid;
    grid-template-columns: 24px 108px minmax(0, 1fr) 144px;
    gap: 10px;
    padding: 7px 14px;
    font-size: 11px;
    font-weight: 600;
    color: var(--text-tertiary);
    border-bottom: 1px solid var(--border);
    background: var(--surface-subtle);
    flex-shrink: 0;
  }

  .align-right {
    text-align: right;
  }

  .rows {
    flex: 1;
    overflow-y: auto;
    min-height: 0;
  }

  .row {
    display: grid;
    grid-template-columns: 24px 108px minmax(0, 1fr) 144px;
    gap: 10px;
    align-items: center;
    padding: 9px 14px;
    border-bottom: 1px solid var(--border);
    cursor: pointer;
  }

  .row:hover {
    background: var(--row-hover);
  }

  .row.selected {
    background: var(--row-selected);
  }

  .row-check {
    display: flex;
    align-items: center;
    justify-content: center;
  }

  .row-size {
    font-family: var(--font-mono);
    font-variant-numeric: tabular-nums;
    font-weight: 600;
    font-size: 12px;
    text-align: right;
    color: var(--text-primary);
    white-space: nowrap;
  }

  .row-size.warn-text {
    color: var(--warn);
    font-weight: 500;
    font-size: 11px;
  }

  .row-private {
    font-size: 10.5px;
    font-weight: 500;
    color: var(--text-secondary);
    margin-top: 1px;
  }

  .row-main {
    min-width: 0;
  }

  .row-path {
    font-family: var(--font-mono);
    font-size: 12px;
    color: var(--text-primary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .row-sub {
    font-size: 11.5px;
    color: var(--text-secondary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    margin-top: 1px;
  }

  .bar-track {
    height: 4px;
    background: var(--canvas);
    border-radius: 2px;
    margin-top: 5px;
    overflow: hidden;
  }

  .bar-fill {
    height: 100%;
    background: var(--accent);
    border-radius: 2px;
  }

  .bar-fill.muted {
    background: var(--text-tertiary);
  }

  .bar-fill.critical {
    background: var(--danger);
  }

  .row-action {
    display: flex;
    justify-content: flex-end;
    align-items: center;
    gap: 6px;
  }

  .section-divider {
    padding: 7px 14px;
    font-size: 11.5px;
    font-weight: 600;
    color: var(--warn);
    background: var(--warn-bg);
    border-bottom: 1px solid var(--warn-border);
    display: flex;
    justify-content: space-between;
    align-items: center;
  }

  .empty-state {
    padding: 48px 24px;
    text-align: center;
    color: var(--text-secondary);
  }

  .empty-title {
    margin: 0 0 6px;
    font-weight: 600;
    color: var(--text-primary);
  }

  .empty-sub {
    margin: 0;
    font-size: 12px;
  }

  .list-footer {
    padding: 9px 14px;
    background: var(--surface-subtle);
    border-top: 1px solid var(--border);
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 12px;
    font-size: 12px;
    color: var(--text-secondary);
    flex-shrink: 0;
  }

  .footer-note {
    font-size: 11px;
    color: var(--text-tertiary);
  }

  .footer-actions {
    display: flex;
    align-items: center;
    gap: 8px;
  }
</style>
