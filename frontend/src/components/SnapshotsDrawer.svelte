<script lang="ts">
  import { formatSnapshotDate } from "../lib/format";
  import { translate, type MessageKey } from "../lib/i18n";
  import type { Locale, SnapshotReport } from "../lib/types";

  interface Props {
    locale: Locale;
    report: SnapshotReport | null;
    loading: boolean;
    onRefresh: () => void;
    onClose: () => void;
    onCopyCommand: (command: string) => void;
  }

  let { locale, report, loading, onRefresh, onClose, onCopyCommand }: Props = $props();

  const t = (key: MessageKey, params?: Record<string, string | number>) =>
    translate(locale, key, params);

  let checkedLabel = $derived(
    report && report.checkedAtUnix > 0 ? formatSnapshotDate(report.checkedAtUnix, locale) : ""
  );
  let snapshotCount = $derived(report?.available ? report.snapshots.length : 0);
  let isTmutilUnavailable = $derived(report?.unavailableReason === "tmutil_unavailable");
</script>

<section class="snapshots-drawer" aria-label={t("snapshots.aria")}>
  <div class="drawer-header">
    <div class="drawer-heading">
      <div class="drawer-title-row">
        <h2 class="drawer-title">{t("snapshots.title")}</h2>
        {#if report?.available}
          <span class="tag" class:warn={snapshotCount > 0}>{snapshotCount}</span>
        {/if}
        {#if checkedLabel}
          <span class="drawer-checked">{t("snapshots.checkedAt", { when: checkedLabel })}</span>
        {/if}
      </div>
      <p class="drawer-subtitle">{t("snapshots.subtitle")}</p>
    </div>

    <div class="drawer-actions">
      <button type="button" class="btn btn-subtle" disabled={loading} onclick={onRefresh}>
        {loading ? t("snapshots.btnRefreshing") : t("snapshots.btnRefresh")}
      </button>
      <button type="button" class="btn btn-subtle" onclick={onClose}>
        {t("snapshots.btnClose")}
      </button>
    </div>
  </div>

  {#if report === null}
    <div class="drawer-state">{t("snapshots.loading")}</div>
  {:else if !report.available}
    <div class="callout warn drawer-callout">
      <strong>
        {isTmutilUnavailable
          ? t("snapshots.unavailableTmutilTitle")
          : t("snapshots.unavailableQueryTitle")}
      </strong>
      <div class="callout-sub">
        {isTmutilUnavailable
          ? t("snapshots.unavailableTmutilBody")
          : t("snapshots.unavailableQueryBody")}
      </div>
      {#if report.detail}
        <div class="detail-mono mono">{report.detail}</div>
      {/if}
    </div>
  {:else if report.snapshots.length === 0}
    <div class="callout drawer-callout">
      <strong>{t("snapshots.emptyTitle")}</strong>
      <div class="callout-sub">{t("snapshots.emptyBody")}</div>
    </div>
  {:else}
    <div class="snap-list" role="list">
      {#each report.snapshots as snap (snap.name)}
        {@const dateLabel =
          snap.createdAtUnix && snap.createdAtUnix > 0
            ? formatSnapshotDate(snap.createdAtUnix, locale)
            : ""}
        <div class="snap-row" role="listitem">
          <div class="snap-main">
            <div class="snap-name mono" title={snap.name}>{snap.name}</div>
            <div class="snap-meta">
              {#if snap.kind === "timemachine"}
                <span>{t("snapshots.kindTimeMachine")}</span>
                {#if dateLabel}
                  <span>· {dateLabel}</span>
                {/if}
                <span>· {t("snapshots.volumeLabel", { volume: snap.volume })}</span>
              {:else}
                {#if dateLabel}
                  <span>{dateLabel}</span>
                  <span>·</span>
                {/if}
                <span>{t("snapshots.volumeLabel", { volume: snap.volume })}</span>
              {/if}
            </div>
          </div>

          <div class="snap-action">
            {#if snap.kind === "timemachine" && snap.guidedDeleteCommand}
              <button
                type="button"
                class="btn btn-subtle"
                title={snap.guidedDeleteCommand}
                aria-label={t("snapshots.copyDeleteCmdAria", { name: snap.name })}
                onclick={() => onCopyCommand(snap.guidedDeleteCommand ?? "")}
              >
                {t("snapshots.copyDeleteCmd")}
              </button>
            {:else if snap.kind === "system"}
              <span class="tag">{t("snapshots.kindSystem")}</span>
            {/if}
          </div>
        </div>
      {/each}
    </div>

    {#if report.guidedThinCommand}
      <div class="thin-bar">
        <div class="thin-meta">
          <span class="thin-label">{t("snapshots.thinLabel")}</span>
          <code class="thin-cmd mono">{report.guidedThinCommand}</code>
        </div>
        <button
          type="button"
          class="btn btn-subtle"
          aria-label={t("snapshots.copyThinCmdAria")}
          onclick={() => onCopyCommand(report.guidedThinCommand)}
        >
          {t("snapshots.copyThinCmd")}
        </button>
      </div>
    {/if}
  {/if}
</section>

<style>
  .snapshots-drawer {
    flex-shrink: 0;
    display: flex;
    flex-direction: column;
    gap: 10px;
    padding: 12px 16px;
    background: var(--surface-subtle);
    border-bottom: 1px solid var(--border);
  }

  .drawer-header {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
  }

  .drawer-heading {
    min-width: 0;
    flex: 1;
  }

  .drawer-title-row {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }

  .drawer-title {
    margin: 0;
    font-size: 13px;
    font-weight: 600;
    color: var(--text-primary);
  }

  .drawer-checked {
    font-size: 11px;
    color: var(--text-secondary);
  }

  .drawer-subtitle {
    margin: 2px 0 0;
    font-size: 11.5px;
    color: var(--text-secondary);
  }

  .drawer-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-shrink: 0;
  }

  .drawer-state {
    padding: 10px 12px;
    border-radius: 6px;
    border: 1px solid var(--border);
    background: var(--surface);
    color: var(--text-secondary);
    font-size: 12px;
  }

  .drawer-callout {
    font-size: 12px;
  }

  .callout-sub {
    margin-top: 2px;
    color: var(--text-secondary);
  }

  .detail-mono {
    margin-top: 6px;
    padding: 6px 8px;
    border-radius: 4px;
    border: 1px solid var(--warn-border);
    background: var(--surface);
    color: var(--text-secondary);
    font-size: 11px;
    word-break: break-word;
    user-select: text;
  }

  .snap-list {
    max-height: 184px;
    overflow-y: auto;
    border: 1px solid var(--border);
    border-radius: 6px;
    background: var(--surface);
  }

  .snap-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 8px 11px;
    border-bottom: 1px solid var(--border);
  }

  .snap-row:last-child {
    border-bottom: 0;
  }

  .snap-main {
    min-width: 0;
    flex: 1;
  }

  .snap-name {
    font-size: 12px;
    color: var(--text-primary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    user-select: text;
  }

  .snap-meta {
    margin-top: 1px;
    display: flex;
    align-items: center;
    gap: 5px;
    flex-wrap: wrap;
    font-size: 11px;
    color: var(--text-secondary);
  }

  .snap-action {
    flex-shrink: 0;
    display: flex;
    align-items: center;
  }

  .thin-bar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 8px 11px;
    border-radius: 6px;
    border: 1px solid var(--border);
    background: var(--canvas);
    flex-wrap: wrap;
  }

  .thin-meta {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
    flex: 1;
  }

  .thin-label {
    font-size: 11px;
    color: var(--text-secondary);
  }

  .thin-cmd {
    font-size: 11.5px;
    color: var(--text-primary);
    word-break: break-all;
    user-select: text;
  }
</style>
