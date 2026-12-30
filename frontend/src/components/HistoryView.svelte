<script lang="ts">
  import { formatBinaryBytes, formatCategoryLabel } from "../lib/format";
  import {
    filterDiffItems,
    formatHistoryOptionLabel,
    formatHistoryTimestamp,
    formatSignedBytes,
    type DiffFilter
  } from "../lib/historyDiff";
  import { translate, type MessageKey } from "../lib/i18n";
  import type { DiffStatus, HistoryEntry, Locale, ScanDiff } from "../lib/types";

  const MAX_RETENTION = 20;

  interface Props {
    locale: Locale;
    entries: HistoryEntry[];
    beforeId: string;
    afterId: string;
    diff: ScanDiff | null;
    loading: boolean;
    errorMessage: string | null;
    isScanning: boolean;
    onSelectBefore: (id: string) => void;
    onSelectAfter: (id: string) => void;
    onRefresh: () => void;
    onDismissError: () => void;
    onStartScan: () => void;
  }

  let {
    locale,
    entries,
    beforeId,
    afterId,
    diff,
    loading,
    errorMessage,
    isScanning,
    onSelectBefore,
    onSelectAfter,
    onRefresh,
    onDismissError,
    onStartScan
  }: Props = $props();

  let activeFilter = $state<DiffFilter>("changed");

  const t = (key: MessageKey, params?: Record<string, string | number>) =>
    translate(locale, key, params);

  let isSameSelection = $derived(Boolean(beforeId && afterId && beforeId === afterId));

  let changedCount = $derived(
    diff ? diff.shrankCount + diff.removedCount + diff.grewCount + diff.addedCount : 0
  );
  let shrankTotal = $derived(diff ? diff.shrankCount + diff.removedCount : 0);
  let grewTotal = $derived(diff ? diff.grewCount + diff.addedCount : 0);
  let addedRemovedTotal = $derived(diff ? diff.addedCount + diff.removedCount : 0);

  let visibleItems = $derived(diff ? filterDiffItems(diff.items, activeFilter) : []);

  function statusLabel(status: DiffStatus): string {
    switch (status) {
      case "shrank":
        return t("history.statusShrank");
      case "grew":
        return t("history.statusGrew");
      case "added":
        return t("history.statusAdded");
      case "removed":
        return t("history.statusRemoved");
      case "unchanged":
        return t("history.statusUnchanged");
      case "unmeasured":
        return t("history.statusUnmeasured");
    }
  }

  function statusTone(status: DiffStatus): "safe" | "danger" | "warn" | "" {
    if (status === "shrank" || status === "removed") return "safe";
    if (status === "grew" || status === "added") return "danger";
    if (status === "unmeasured") return "warn";
    return "";
  }
</script>

<section class="history-wrap" aria-label={t("history.aria")}>
  <div class="history-header">
    <div class="history-heading">
      <h2 class="history-title">{t("history.title")}</h2>
      <p class="history-subtitle">{t("history.subtitle", { max: MAX_RETENTION })}</p>
    </div>
    <div class="history-actions">
      <button type="button" class="btn btn-subtle" disabled={loading} onclick={onRefresh}>
        {t("history.btnRefresh")}
      </button>
    </div>
  </div>

  {#if errorMessage}
    <div class="callout danger history-error" role="alert">
      <span>{errorMessage}</span>
      <button type="button" class="btn btn-subtle" onclick={onDismissError}>
        {t("history.btnClose")}
      </button>
    </div>
  {/if}

  {#if entries.length === 0}
    <div class="history-empty">
      <p class="history-empty-title">{t("history.emptyTitle")}</p>
      <p class="history-empty-sub">{t("history.emptySub")}</p>
      <button
        type="button"
        class="btn btn-primary"
        disabled={isScanning}
        onclick={onStartScan}
      >
        {t("history.btnStartScan")}
      </button>
    </div>
  {:else if entries.length === 1}
    {@const only = entries[0]}
    <div class="history-empty">
      <p class="history-empty-title">{t("history.singleTitle")}</p>
      <p class="history-empty-sub">{t("history.singleSub")}</p>
      <p class="history-single-meta mono">
        {t("history.singleMeta", {
          when: formatHistoryTimestamp(only.generatedAt, locale),
          free: formatBinaryBytes(only.volumeAvailableBytes, locale),
          count: only.overviewCount + only.dumpsCount
        })}
      </p>
      <button
        type="button"
        class="btn btn-primary"
        disabled={isScanning}
        onclick={onStartScan}
      >
        {t("history.btnNewScan")}
      </button>
    </div>
  {:else}
    <div class="compare-bar">
      <label class="picker">
        <span class="picker-label">{t("history.beforeLabel")}</span>
        <select
          class="picker-select mono"
          value={beforeId}
          onchange={(e) => onSelectBefore(e.currentTarget.value)}
        >
          {#each entries as entry (entry.id)}
            <option value={entry.id}>{formatHistoryOptionLabel(entry, locale)}</option>
          {/each}
        </select>
      </label>

      <span class="vs-sep" aria-hidden="true">→</span>

      <label class="picker">
        <span class="picker-label">{t("history.afterLabel")}</span>
        <select
          class="picker-select mono"
          value={afterId}
          onchange={(e) => onSelectAfter(e.currentTarget.value)}
        >
          {#each entries as entry (entry.id)}
            <option value={entry.id}>{formatHistoryOptionLabel(entry, locale)}</option>
          {/each}
        </select>
      </label>
    </div>

    {#if isSameSelection}
      <div class="callout warn">{t("history.sameScanWarn")}</div>
    {:else if loading && !diff}
      <div class="history-state">{t("history.loading")}</div>
    {:else if diff}
      <div class="summary-grid">
        <div
          class="summary-card"
          class:positive={diff.volumeAvailableDelta > 0}
          class:negative={diff.volumeAvailableDelta < 0}
        >
          <div class="card-label">{t("history.cardVolumeFree")}</div>
          <div class="card-value mono">{formatSignedBytes(diff.volumeAvailableDelta, locale)}</div>
          <div class="card-sub mono">
            {t("history.cardVolumeSub", {
              before: formatBinaryBytes(diff.before.volumeAvailableBytes, locale),
              after: formatBinaryBytes(diff.after.volumeAvailableBytes, locale)
            })}
          </div>
        </div>

        <div
          class="summary-card"
          class:positive={diff.measuredDelta < 0}
          class:negative={diff.measuredDelta > 0}
        >
          <div class="card-label">{t("history.cardMeasured")}</div>
          <div class="card-value mono">{formatSignedBytes(diff.measuredDelta, locale)}</div>
          <div class="card-sub mono">
            {t("history.cardMeasuredSub", {
              before: formatBinaryBytes(diff.before.totalMeasuredBytes, locale),
              after: formatBinaryBytes(diff.after.totalMeasuredBytes, locale)
            })}
          </div>
        </div>

        <div
          class="summary-card"
          class:positive={diff.quarantineBytesDelta < 0}
          class:negative={diff.quarantineBytesDelta > 0}
        >
          <div class="card-label">{t("history.cardQuarantine")}</div>
          <div class="card-value mono">{formatSignedBytes(diff.quarantineBytesDelta, locale)}</div>
          <div class="card-sub mono">
            {t("history.cardQuarantineSub", {
              before: formatBinaryBytes(diff.before.quarantineBytes, locale),
              after: formatBinaryBytes(diff.after.quarantineBytes, locale)
            })}
          </div>
        </div>
      </div>

      <div class="filter-row" role="group" aria-label={t("history.filterAria")}>
        <button
          type="button"
          class="filter-pill"
          class:active={activeFilter === "changed"}
          aria-pressed={activeFilter === "changed"}
          onclick={() => (activeFilter = "changed")}
        >
          {t("history.filterChanged", { count: changedCount })}
        </button>
        <button
          type="button"
          class="filter-pill"
          class:active={activeFilter === "shrank"}
          aria-pressed={activeFilter === "shrank"}
          onclick={() => (activeFilter = "shrank")}
        >
          {t("history.filterShrank", { count: shrankTotal })}
        </button>
        <button
          type="button"
          class="filter-pill"
          class:active={activeFilter === "grew"}
          aria-pressed={activeFilter === "grew"}
          onclick={() => (activeFilter = "grew")}
        >
          {t("history.filterGrew", { count: grewTotal })}
        </button>
        <button
          type="button"
          class="filter-pill"
          class:active={activeFilter === "added_removed"}
          aria-pressed={activeFilter === "added_removed"}
          onclick={() => (activeFilter = "added_removed")}
        >
          {t("history.filterAddedRemoved", { count: addedRemovedTotal })}
        </button>
        <button
          type="button"
          class="filter-pill"
          class:active={activeFilter === "all"}
          aria-pressed={activeFilter === "all"}
          onclick={() => (activeFilter = "all")}
        >
          {t("history.filterAll", { count: diff.items.length })}
        </button>
      </div>

      {#if visibleItems.length === 0}
        <div class="history-state">
          {changedCount === 0 && activeFilter === "changed"
            ? t("history.noDiffItems")
            : t("history.noFilterMatches")}
        </div>
      {:else}
        <div class="diff-table-wrap">
          <table class="diff-table">
            <thead>
              <tr>
                <th>{t("history.colPath")}</th>
                <th class="num">{t("history.colBefore")}</th>
                <th class="num">{t("history.colAfter")}</th>
                <th class="num">{t("history.colDelta")}</th>
              </tr>
            </thead>
            <tbody>
              {#each visibleItems as item (item.path)}
                {@const tone = statusTone(item.status)}
                <tr>
                  <td class="path-cell">
                    <div class="path-main mono" title={item.path}>{item.path}</div>
                    <div class="path-meta">
                      <span>{formatCategoryLabel(item.category, locale)}</span>
                      {#if item.source === "dumps"}
                        <span>· {t("history.sourceDumps")}</span>
                      {/if}
                    </div>
                  </td>
                  <td class="num mono">{formatBinaryBytes(item.beforeBytes, locale)}</td>
                  <td class="num mono">{formatBinaryBytes(item.afterBytes, locale)}</td>
                  <td class="num delta-cell">
                    <span
                      class="delta-val mono"
                      class:positive={item.status === "shrank" || item.status === "removed"}
                      class:negative={item.status === "grew" || item.status === "added"}
                    >
                      {item.status === "unmeasured"
                        ? "—"
                        : formatSignedBytes(item.deltaBytes, locale)}
                    </span>
                    <span class={`tag ${tone}`}>{statusLabel(item.status)}</span>
                  </td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    {/if}
  {/if}
</section>

<style>
  .history-wrap {
    flex: 1;
    overflow-y: auto;
    padding: 18px 22px 28px;
    max-width: 1120px;
    width: 100%;
    margin: 0 auto;
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .history-header {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
  }

  .history-heading {
    min-width: 0;
  }

  .history-title {
    margin: 0;
    font-size: 16px;
    font-weight: 600;
    color: var(--text-primary);
  }

  .history-subtitle {
    margin: 3px 0 0;
    font-size: 12px;
    color: var(--text-secondary);
  }

  .history-actions {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .history-error {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  .history-empty {
    margin: 32px auto 0;
    max-width: 460px;
    text-align: center;
    padding: 24px 20px;
    border-radius: 10px;
    border: 1px solid var(--border);
    background: var(--surface);
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 10px;
  }

  .history-empty-title {
    margin: 0;
    font-size: 14px;
    font-weight: 600;
    color: var(--text-primary);
  }

  .history-empty-sub {
    margin: 0;
    font-size: 12px;
    color: var(--text-secondary);
  }

  .history-single-meta {
    margin: 2px 0 4px;
    font-size: 11.5px;
    color: var(--text-primary);
    background: var(--surface-subtle);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 5px 10px;
  }

  .compare-bar {
    display: flex;
    align-items: flex-end;
    gap: 12px;
    flex-wrap: wrap;
    padding: 12px 14px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 8px;
  }

  .picker {
    display: flex;
    flex-direction: column;
    gap: 4px;
    flex: 1;
    min-width: 240px;
  }

  .picker-label {
    font-size: 11px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.03em;
    color: var(--text-secondary);
  }

  .picker-select {
    font-size: 12px;
    padding: 6px 9px;
    border-radius: 6px;
    border: 1px solid var(--border-strong);
    background: var(--surface-subtle);
    color: var(--text-primary);
  }

  .vs-sep {
    font-size: 14px;
    color: var(--text-tertiary);
    padding-bottom: 6px;
  }

  .summary-grid {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 12px;
  }

  .summary-card {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 12px 14px;
    display: flex;
    flex-direction: column;
    gap: 3px;
  }

  .summary-card.positive {
    background: var(--ok-bg);
    border-color: var(--border);
  }

  .summary-card.negative {
    background: var(--danger-bg);
    border-color: var(--danger-border);
  }

  .card-label {
    font-size: 11.5px;
    color: var(--text-secondary);
  }

  .card-value {
    font-size: 18px;
    font-weight: 600;
    color: var(--text-primary);
  }

  .summary-card.positive .card-value {
    color: var(--ok);
  }

  .summary-card.negative .card-value {
    color: var(--danger);
  }

  .card-sub {
    font-size: 11px;
    color: var(--text-secondary);
  }

  .filter-row {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }

  .filter-pill {
    border: 1px solid var(--border);
    background: var(--surface);
    color: var(--text-secondary);
    font-family: var(--font-ui);
    font-size: 12px;
    font-weight: 500;
    padding: 4px 10px;
    border-radius: 99px;
    cursor: pointer;
  }

  .filter-pill:hover:not(.active) {
    color: var(--text-primary);
    background: var(--row-hover);
  }

  .filter-pill.active {
    background: var(--accent-soft);
    border-color: var(--accent);
    color: var(--accent);
  }

  .history-state {
    padding: 16px;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: var(--surface);
    color: var(--text-secondary);
    font-size: 12.5px;
    text-align: center;
  }

  .diff-table-wrap {
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--surface);
    overflow: hidden;
  }

  .diff-table {
    width: 100%;
    border-collapse: collapse;
    font-size: 12.5px;
  }

  .diff-table thead th {
    text-align: left;
    font-size: 11px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.03em;
    color: var(--text-secondary);
    background: var(--surface-subtle);
    padding: 9px 12px;
    border-bottom: 1px solid var(--border);
  }

  .diff-table tbody td {
    padding: 9px 12px;
    border-bottom: 1px solid var(--border);
    vertical-align: middle;
  }

  .diff-table tbody tr:last-child td {
    border-bottom: 0;
  }

  .diff-table tbody tr:hover {
    background: var(--row-hover);
  }

  .diff-table th.num,
  .diff-table td.num {
    text-align: right;
    white-space: nowrap;
  }

  .path-cell {
    max-width: 520px;
  }

  .path-main {
    font-size: 12px;
    color: var(--text-primary);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    user-select: text;
  }

  .path-meta {
    margin-top: 2px;
    font-size: 11px;
    color: var(--text-secondary);
    display: flex;
    align-items: center;
    gap: 5px;
  }

  .delta-cell {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 8px;
  }

  .delta-val {
    font-weight: 600;
    color: var(--text-primary);
  }

  .delta-val.positive {
    color: var(--ok);
  }

  .delta-val.negative {
    color: var(--danger);
  }

  @media (max-width: 720px) {
    .summary-grid {
      grid-template-columns: 1fr;
    }
  }
</style>
