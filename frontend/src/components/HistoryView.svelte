<script lang="ts">
  import { Button, ModeBadge, NoticeCallout, type ModeBadgeTone } from "../design-system";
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
    onSwap?: () => void;
    onRefresh?: () => void;
    onDismissError: () => void;
    onStartScan: () => void;
    onCopyPath?: (path: string) => Promise<boolean> | boolean;
    onRevealPath?: (path: string) => void;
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
    onSwap,
    onRefresh,
    onDismissError,
    onStartScan,
    onCopyPath,
    onRevealPath
  }: Props = $props();

  let activeFilter = $state<DiffFilter>("changed");
  let copiedPath = $state<string | null>(null);
  let copyTimer: ReturnType<typeof setTimeout> | null = null;
  let lastDiffPair = "";

  async function handleCopyPathClick(path: string) {
    if (!onCopyPath) return;
    const ok = await onCopyPath(path);
    if (ok) {
      if (copyTimer) clearTimeout(copyTimer);
      copiedPath = path;
      copyTimer = setTimeout(() => {
        copiedPath = null;
        copyTimer = null;
      }, 1800);
    }
  }

  $effect(() => {
    return () => {
      if (copyTimer) clearTimeout(copyTimer);
    };
  });

  $effect(() => {
    const pairKey = diff ? `${diff.before.id}::${diff.after.id}` : "";
    if (pairKey && pairKey !== lastDiffPair) {
      lastDiffPair = pairKey;
      if (diff && diff.items.length > 0 && filterDiffItems(diff.items, activeFilter).length === 0) {
        const nextChanged =
          diff.shrankCount + diff.removedCount + diff.grewCount + diff.addedCount;
        activeFilter = nextChanged > 0 ? "changed" : "all";
      }
    }
  });

  const t = (key: MessageKey, params?: Record<string, string | number>) =>
    translate(locale, key, params);

  let isSameSelection = $derived(Boolean(beforeId && afterId && beforeId === afterId));
  let isReversedOrder = $derived(
    Boolean(diff && !isSameSelection && Date.parse(diff.before.generatedAt) > Date.parse(diff.after.generatedAt))
  );

  let changedCount = $derived(
    diff ? diff.shrankCount + diff.removedCount + diff.grewCount + diff.addedCount : 0
  );
  let shrankTotal = $derived(diff ? diff.shrankCount + diff.removedCount : 0);
  let grewTotal = $derived(diff ? diff.grewCount + diff.addedCount : 0);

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

  function statusBadgeTone(status: DiffStatus): ModeBadgeTone {
    if (status === "shrank" || status === "removed") return "reversible";
    if (status === "grew" || status === "added") return "protected";
    if (status === "unmeasured") return "guided";
    return "neutral";
  }
</script>

<section class="history-wrap" aria-label={t("history.aria")}>
  <div class="history-header">
    <p class="history-subtitle">{t("history.subtitle", { max: MAX_RETENTION })}</p>
    {#if (loading && diff) || onRefresh}
      <div class="history-actions">
        {#if loading && diff}
          <span class="updating-label">{t("history.updating")}</span>
        {/if}
        {#if onRefresh}
          <Button variant="subtle" disabled={loading} onclick={onRefresh}>
            {t("history.btnRefresh")}
          </Button>
        {/if}
      </div>
    {/if}
  </div>

  {#if errorMessage}
    <NoticeCallout tone="danger" role="alert">
      <span>{errorMessage}</span>
      {#snippet actions()}
        <Button variant="subtle" onclick={onDismissError}>
          {t("history.btnClose")}
        </Button>
      {/snippet}
    </NoticeCallout>
  {/if}

  {#if entries.length === 0}
    <div class="history-empty">
      <p class="history-empty-title">{t("history.emptyTitle")}</p>
      <p class="history-empty-sub">{t("history.emptySub")}</p>
      <Button variant="primary" disabled={isScanning} onclick={onStartScan}>
        {t("history.btnStartScan")}
      </Button>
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
      <Button variant="primary" disabled={isScanning} onclick={onStartScan}>
        {t("history.btnNewScan")}
      </Button>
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

      {#if onSwap}
        <Button
          variant="subtle"
          class="swap-btn"
          disabled={isSameSelection || loading}
          ariaLabel={t("history.btnSwap")}
          title={t("history.btnSwap")}
          onclick={onSwap}
        >
          <svg width="13" height="13" viewBox="0 0 14 14" fill="none" aria-hidden="true">
            <path d="M2.5 5H11.5M11.5 5L9 2.5M11.5 9H2.5M2.5 9L5 11.5" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
        </Button>
      {:else}
        <span class="vs-sep" aria-hidden="true">
          <svg width="13" height="13" viewBox="0 0 14 14" fill="none">
            <path d="M2.5 7H11.5M11.5 7L8.2 3.7M11.5 7L8.2 10.3" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
        </span>
      {/if}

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
      <NoticeCallout tone="warn">
        <span>{t("history.sameScanWarn")}</span>
      </NoticeCallout>
    {:else if loading && !diff}
      <div class="history-state">{t("history.loading")}</div>
    {:else if diff}
      {#if isReversedOrder}
        <NoticeCallout tone="warn" role="status">
          <span>{t("history.reversedWarn")}</span>
          {#snippet actions()}
            {#if onSwap}
              <Button variant="subtle" onclick={onSwap}>
                {t("history.btnRestoreOrder")}
              </Button>
            {/if}
          {/snippet}
        </NoticeCallout>
      {/if}

      <div class="summary-strip" class:is-loading={loading} aria-busy={loading}>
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

        <div class="summary-card">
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
          disabled={changedCount === 0 && activeFilter !== "changed"}
          onclick={() => (activeFilter = "changed")}
        >
          {t("history.filterChanged", { count: changedCount })}
        </button>
        <button
          type="button"
          class="filter-pill"
          class:active={activeFilter === "shrank"}
          aria-pressed={activeFilter === "shrank"}
          disabled={shrankTotal === 0 && activeFilter !== "shrank"}
          onclick={() => (activeFilter = "shrank")}
        >
          {t("history.filterShrank", { count: shrankTotal })}
        </button>
        <button
          type="button"
          class="filter-pill"
          class:active={activeFilter === "grew"}
          aria-pressed={activeFilter === "grew"}
          disabled={grewTotal === 0 && activeFilter !== "grew"}
          onclick={() => (activeFilter = "grew")}
        >
          {t("history.filterGrew", { count: grewTotal })}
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
        <div class="diff-table-wrap" class:is-loading={loading} aria-busy={loading}>
          <table class="diff-table">
            <thead>
              <tr>
                <th class="col-path">{t("history.colPath")}</th>
                <th class="num col-bytes">{t("history.colBefore")}</th>
                <th class="num col-bytes">{t("history.colAfter")}</th>
                <th class="num col-delta">{t("history.colDelta")}</th>
              </tr>
            </thead>
            <tbody>
              {#each visibleItems as item (item.path)}
                <tr>
                  <td class="path-cell">
                    <div class="path-main mono" title={item.path}>{item.path}</div>
                    <div class="path-meta">
                      <span>{formatCategoryLabel(item.category, locale)}</span>
                      {#if item.source === "dumps"}
                        <span>· {t("history.sourceDumps")}</span>
                      {/if}
                      {#if onCopyPath}
                        <button
                          type="button"
                          class="row-inline-action"
                          class:is-copied={copiedPath === item.path}
                          aria-label={t("history.copyPathAria", { path: item.path })}
                          onclick={() => handleCopyPathClick(item.path)}
                        >
                          {copiedPath === item.path ? t("insp.btnCopied") : t("history.btnCopyPath")}
                        </button>
                      {/if}
                      {#if onRevealPath && item.status !== "removed"}
                        <button
                          type="button"
                          class="row-inline-action"
                          aria-label={t("history.revealPathAria", { path: item.path })}
                          onclick={() => onRevealPath(item.path)}
                        >
                          {t("history.btnRevealPath")}
                        </button>
                      {/if}
                    </div>
                  </td>
                  <td class="num mono">{formatBinaryBytes(item.beforeBytes, locale)}</td>
                  <td class="num mono">{formatBinaryBytes(item.afterBytes, locale)}</td>
                  <td class="num delta-cell">
                    <div class="delta-cell-inner">
                      <span
                        class="delta-val mono"
                        class:positive={item.status === "shrank" || item.status === "removed"}
                        class:negative={item.status === "grew" || item.status === "added"}
                      >
                        {item.status === "unmeasured"
                          ? "—"
                          : formatSignedBytes(item.deltaBytes, locale)}
                      </span>
                      <ModeBadge tone={statusBadgeTone(item.status)} label={statusLabel(item.status)} />
                    </div>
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
    width: 100%;
    display: flex;
    flex-direction: column;
    gap: 14px;
    background: var(--color-surface);
  }

  .history-header {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
  }

  .history-subtitle {
    margin: 3px 0 0;
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
  }

  .history-actions {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .history-empty {
    margin: 32px auto 0;
    max-width: 460px;
    text-align: center;
    padding: 24px 20px;
    border-radius: var(--radius-lg);
    border: 1px solid var(--color-border);
    background: var(--color-bg);
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 10px;
  }

  .history-empty-title {
    margin: 0;
    font-size: var(--text-md);
    font-weight: var(--font-weight-semibold);
    color: var(--color-text);
  }

  .history-empty-sub {
    margin: 0;
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
  }

  .history-single-meta {
    margin: 2px 0 4px;
    font-size: var(--text-xs);
    color: var(--color-text);
    background: var(--color-surface);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-md);
    padding: 5px 10px;
  }

  .compare-bar {
    display: flex;
    align-items: flex-end;
    gap: 10px;
    flex-wrap: wrap;
    padding: 12px 14px;
    background: var(--color-bg);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
  }

  .picker {
    display: flex;
    flex-direction: column;
    gap: 4px;
    flex: 1;
    min-width: 220px;
  }

  .picker-label {
    font-size: var(--text-xs);
    font-weight: var(--font-weight-semibold);
    letter-spacing: var(--tracking-caps);
    text-transform: uppercase;
    color: var(--color-text-tertiary);
  }

  .picker-select {
    font-size: var(--text-xs);
    height: 30px;
    padding: 0 9px;
    border-radius: var(--radius-md);
    border: 1px solid var(--color-border-strong);
    background: var(--color-surface);
    color: var(--color-text);
  }

  .compare-bar :global(.swap-btn) {
    height: 30px;
    padding: 0 10px;
  }

  .vs-sep {
    font-size: var(--text-md);
    color: var(--color-text-tertiary);
    padding-bottom: 6px;
  }

  /* Hairline summary strip — no tinted SaaS KPI boxes */
  .summary-strip {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    border-top: 1px solid var(--color-border);
    border-bottom: 1px solid var(--color-border);
  }

  .summary-card {
    padding: 12px 16px;
    display: flex;
    flex-direction: column;
    gap: 3px;
    border-right: 1px solid var(--color-border);
  }

  .summary-card:first-child {
    padding-left: 0;
  }

  .summary-card:last-child {
    border-right: 0;
    padding-right: 0;
  }

  .card-label {
    font-size: var(--text-xs);
    color: var(--color-text-tertiary);
  }

  .card-value {
    font-size: var(--text-xl);
    font-weight: var(--font-weight-semibold);
    letter-spacing: var(--tracking-hero);
    line-height: var(--leading-tight);
    color: var(--color-text);
  }

  .summary-card.positive .card-value {
    color: var(--color-ok);
  }

  .summary-card.negative .card-value {
    color: var(--color-danger-text);
  }

  .card-sub {
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
  }

  .filter-row {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
  }

  .filter-pill {
    border: 1px solid var(--color-border);
    background: var(--color-surface);
    color: var(--color-text-secondary);
    font-family: var(--font-ui);
    font-size: var(--text-xs);
    font-weight: var(--font-weight-medium);
    height: 26px;
    padding: 0 10px;
    border-radius: 999px;
    cursor: pointer;
    transition:
      background-color var(--motion-state),
      border-color var(--motion-state),
      color var(--motion-state);
  }

  .filter-pill:hover:not(.active) {
    color: var(--color-text);
    background: var(--color-subtle);
  }

  .filter-pill.active {
    background: var(--color-primary-soft);
    border-color: transparent;
    color: var(--color-primary-text);
    font-weight: var(--font-weight-semibold);
  }

  .history-state {
    padding: 18px;
    border-radius: var(--radius-lg);
    border: 1px solid var(--color-border);
    background: var(--color-bg);
    color: var(--color-text-secondary);
    font-size: var(--text-xs);
    text-align: center;
  }

  .filter-pill:disabled {
    opacity: var(--opacity-disabled);
    cursor: not-allowed;
  }

  .row-inline-action {
    border: 0;
    background: transparent;
    color: var(--color-primary-text);
    font: inherit;
    display: inline-flex;
    align-items: center;
    min-height: 24px;
    padding: 0 4px;
    margin-left: 2px;
    cursor: pointer;
  }

  .row-inline-action:hover {
    text-decoration: underline;
    text-underline-offset: 2px;
  }

  .updating-label {
    font-size: var(--text-xs);
    color: var(--color-text-tertiary);
  }

  .is-loading {
    opacity: 0.6;
    transition: opacity var(--motion-state);
  }

  .diff-table-wrap {
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    background: var(--color-surface);
    overflow-x: auto;
  }

  .diff-table {
    width: 100%;
    min-width: 580px;
    table-layout: fixed;
    border-collapse: collapse;
    font-size: var(--text-sm);
  }

  .col-path {
    width: auto;
  }

  .col-bytes {
    width: 96px;
  }

  .col-delta {
    width: 176px;
  }

  .diff-table thead th {
    text-align: left;
    font-size: var(--text-xs);
    font-weight: var(--font-weight-semibold);
    color: var(--color-text-tertiary);
    background: var(--color-bg);
    padding: 9px 12px;
    border-bottom: 1px solid var(--color-border);
  }

  .diff-table tbody td {
    padding: 9px 12px;
    border-bottom: 1px solid var(--color-border);
    vertical-align: middle;
  }

  .diff-table tbody tr:last-child td {
    border-bottom: 0;
  }

  .diff-table tbody tr:hover {
    background: var(--color-subtle);
  }

  .diff-table th.num,
  .diff-table td.num {
    text-align: right;
    white-space: nowrap;
  }

  .path-cell {
    max-width: 480px;
  }

  .path-main {
    font-size: var(--text-xs);
    color: var(--color-text);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    user-select: text;
  }

  .row-inline-action.is-copied {
    color: var(--color-ok);
  }

  .path-meta {
    margin-top: 2px;
    font-size: var(--text-xs);
    color: var(--color-text-tertiary);
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 5px;
  }

  .delta-cell-inner {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 8px;
  }

  .delta-val {
    font-size: var(--text-xs);
    font-weight: var(--font-weight-semibold);
    color: var(--color-text);
  }

  .delta-val.positive {
    color: var(--color-ok);
  }

  .delta-val.negative {
    color: var(--color-danger-text);
  }

  @media (max-width: 720px) {
    .summary-strip {
      grid-template-columns: 1fr;
    }

    .summary-card {
      border-right: 0;
      border-bottom: 1px solid var(--color-border);
      padding: 12px 0;
    }

    .summary-card:last-child {
      border-bottom: 0;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .filter-pill,
    .is-loading {
      transition: none;
    }
  }
</style>
