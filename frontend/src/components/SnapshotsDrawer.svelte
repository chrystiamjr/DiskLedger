<script lang="ts">
  import { onMount } from "svelte";
  import { Button, CommandRow, ModeBadge, NoticeCallout } from "../design-system";
  import { formatSnapshotDate } from "../lib/format";
  import { translate, type MessageKey } from "../lib/i18n";
  import type { Locale, SnapshotReport } from "../lib/types";

  interface Props {
    locale: Locale;
    report: SnapshotReport | null;
    loading: boolean;
    onRefresh: () => void;
    onClose: () => void;
    onCopyCommand: (command: string) => Promise<boolean> | boolean;
  }

  let { locale, report, loading, onRefresh, onClose, onCopyCommand }: Props = $props();

  const t = (key: MessageKey, params?: Record<string, string | number>) =>
    translate(locale, key, params);

  let checkedLabel = $derived(
    report && report.checkedAtUnix > 0 ? formatSnapshotDate(report.checkedAtUnix, locale) : ""
  );
  let snapshotCount = $derived(report?.available ? report.snapshots.length : 0);
  let isTmutilUnavailable = $derived(report?.unavailableReason === "tmutil_unavailable");

  let drawerEl = $state<HTMLDivElement | null>(null);
  let closeBtnEl = $state<HTMLButtonElement | null>(null);

  onMount(() => {
    const previousActive =
      document.activeElement instanceof HTMLElement ? document.activeElement : null;
    queueMicrotask(() => closeBtnEl?.focus());
    return () => {
      queueMicrotask(() => previousActive?.focus());
    };
  });

  function handleWindowKeydown(event: KeyboardEvent) {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      onClose();
    }
  }

  function handleDrawerKeydown(event: KeyboardEvent) {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      onClose();
      return;
    }
    if (event.key !== "Tab" || !drawerEl) return;
    const focusables = Array.from(
      drawerEl.querySelectorAll<HTMLElement>(
        'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'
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
</script>

<svelte:window onkeydown={handleWindowKeydown} />

<div class="snap-overlay" role="presentation" onclick={onClose}>
  <div
    bind:this={drawerEl}
    class="snapshots-drawer"
    role="dialog"
    aria-modal="true"
    aria-label={t("snapshots.aria")}
    tabindex="-1"
    onclick={(e) => e.stopPropagation()}
    onkeydown={handleDrawerKeydown}
  >
    <div class="drawer-header">
      <div class="drawer-heading">
        <div class="drawer-title-row">
          <h2 class="drawer-title">{t("snapshots.title")}</h2>
          {#if report?.available}
            <ModeBadge
              tone={snapshotCount > 0 ? "guided" : "neutral"}
              label={String(snapshotCount)}
            />
          {/if}
          {#if checkedLabel}
            <span class="drawer-checked">{t("snapshots.checkedAt", { when: checkedLabel })}</span>
          {/if}
        </div>
        <p class="drawer-subtitle">{t("snapshots.subtitle")}</p>
      </div>

      <div class="drawer-actions">
        <Button variant="subtle" disabled={loading} onclick={onRefresh}>
          {loading ? t("snapshots.btnRefreshing") : t("snapshots.btnRefresh")}
        </Button>
        <Button bind:element={closeBtnEl} variant="subtle" onclick={onClose}>
          {t("snapshots.btnClose")}
        </Button>
      </div>
    </div>

    <div class="drawer-body">
      {#if report === null}
        <div class="drawer-state">{t("snapshots.loading")}</div>
      {:else if !report.available}
        <NoticeCallout
          tone="warn"
          title={isTmutilUnavailable
            ? t("snapshots.unavailableTmutilTitle")
            : t("snapshots.unavailableQueryTitle")}
        >
          <div>
            {isTmutilUnavailable
              ? t("snapshots.unavailableTmutilBody")
              : t("snapshots.unavailableQueryBody")}
          </div>
          {#if report.detail}
            <div class="detail-mono mono">{report.detail}</div>
          {/if}
        </NoticeCallout>
      {:else if report.snapshots.length === 0}
        <NoticeCallout tone="neutral" title={t("snapshots.emptyTitle")}>
          <div>{t("snapshots.emptyBody")}</div>
        </NoticeCallout>
      {:else}
        <div class="snap-list" role="list">
          {#each report.snapshots as snap (snap.name)}
            {@const dateLabel =
              snap.createdAtUnix && snap.createdAtUnix > 0
                ? formatSnapshotDate(snap.createdAtUnix, locale)
                : ""}
            <div class="snap-row" role="listitem">
              <div class="snap-main">
                <div class="snap-head">
                  <div class="snap-name mono" title={snap.name}>{snap.name}</div>
                  {#if snap.kind === "system"}
                    <ModeBadge tone="neutral" label={t("snapshots.kindSystem")} />
                  {/if}
                </div>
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

              {#if snap.kind === "timemachine" && snap.guidedDeleteCommand}
                <CommandRow
                  command={snap.guidedDeleteCommand}
                  copyLabel={t("snapshots.copyDeleteCmd")}
                  copiedLabel={t("insp.btnCopied")}
                  copyFailedLabel={t("insp.btnCopyFailed")}
                  copyAriaLabel={t("snapshots.copyDeleteCmdAria", { name: snap.name })}
                  onCopy={onCopyCommand}
                />
              {/if}
            </div>
          {/each}
        </div>

        {#if report.guidedThinCommand}
          <div class="thin-wrap">
            <span class="thin-label">{t("snapshots.thinLabel")}</span>
            <CommandRow
              command={report.guidedThinCommand}
              copyLabel={t("snapshots.copyThinCmd")}
              copiedLabel={t("insp.btnCopied")}
              copyFailedLabel={t("insp.btnCopyFailed")}
              copyAriaLabel={t("snapshots.copyThinCmdAria")}
              onCopy={onCopyCommand}
            />
          </div>
        {/if}
      {/if}
    </div>
  </div>
</div>

<style>
  .snap-overlay {
    position: fixed;
    inset: 0;
    z-index: 50;
    background: rgba(0, 0, 0, 0.34);
    display: flex;
    justify-content: flex-end;
  }

  .snapshots-drawer {
    width: min(500px, 92%);
    height: 100%;
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 16px;
    background: var(--color-bg);
    box-shadow: var(--shadow-drawer);
    overflow: hidden;
  }

  .drawer-header {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    flex-shrink: 0;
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
    font-size: var(--text-md);
    font-weight: var(--font-weight-semibold);
    color: var(--color-text);
  }

  .drawer-checked {
    font-size: var(--text-xs);
    color: var(--color-text-tertiary);
  }

  .drawer-subtitle {
    margin: 3px 0 0;
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
  }

  .drawer-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-shrink: 0;
  }

  .drawer-body {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .drawer-state {
    padding: 12px;
    border-radius: var(--radius-md);
    border: 1px solid var(--color-border);
    background: var(--color-surface);
    color: var(--color-text-secondary);
    font-size: var(--text-xs);
  }

  .detail-mono {
    margin-top: 4px;
    padding: 6px 8px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--color-warn-border);
    background: var(--color-surface);
    color: var(--color-text-secondary);
    font-size: var(--text-xs);
    word-break: break-word;
    user-select: text;
  }

  .snap-list {
    border: 1px solid var(--color-border);
    border-radius: var(--radius-md);
    background: var(--color-surface);
    overflow: hidden;
  }

  .snap-row {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 10px 12px;
    border-bottom: 1px solid var(--color-border);
  }

  .snap-row:last-child {
    border-bottom: 0;
  }

  .snap-main {
    min-width: 0;
  }

  .snap-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }

  .snap-name {
    font-size: var(--text-xs);
    color: var(--color-text);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    user-select: text;
    min-width: 0;
  }

  .snap-meta {
    margin-top: 2px;
    display: flex;
    align-items: center;
    gap: 5px;
    flex-wrap: wrap;
    font-size: var(--text-xs);
    color: var(--color-text-tertiary);
  }

  .thin-wrap {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .thin-label {
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
  }
</style>
