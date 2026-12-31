<script lang="ts">
  import { SvelteSet } from "svelte/reactivity";
  import { Button, Checkbox, ModeBadge, NoticeCallout } from "../design-system";
  import { summarizeStagedQuarantine } from "../lib/areaList";
  import {
    formatBinaryBytes,
    formatCategoryLabel,
    formatStagedAt
  } from "../lib/format";
  import { shortenHomePath } from "../lib/paths";
  import { translate, type MessageKey } from "../lib/i18n";
  import type { Locale, QuarantineEntry } from "../lib/types";

  interface Props {
    locale: Locale;
    entries: QuarantineEntry[];
    homeDir: string;
    busyEntryId: string | null;
    purging: boolean;
    errorMessage: string | null;
    snapshotCount: number;
    onRestore: (entryId: string) => void;
    onPurge: (entryIds: string[]) => Promise<{ ok: boolean; error?: string }>;
    onDismissError: () => void;
    onOpenSnapshots: () => void;
    onOpenHistory?: () => void;
    onRunVerificationScan?: () => void;
    onGoToOverview?: () => void;
    onModalOpenChange?: (open: boolean) => void;
  }

  let {
    locale,
    entries,
    homeDir,
    busyEntryId,
    purging,
    errorMessage,
    snapshotCount,
    onRestore,
    onPurge,
    onDismissError,
    onOpenSnapshots,
    onOpenHistory,
    onRunVerificationScan,
    onGoToOverview,
    onModalOpenChange
  }: Props = $props();

  const t = (key: MessageKey, params?: Record<string, string | number>) =>
    translate(locale, key, params);

  let purgeModalOpen = $state(false);
  let purgeModalError = $state<string | null>(null);
  let lastPurgeReceipt = $state<{ count: number; bytes: number } | null>(null);
  let selectedIds = new SvelteSet<string>();
  let cancelBtnEl = $state<HTMLButtonElement | null>(null);
  let receiptCloseBtnEl = $state<HTMLButtonElement | null>(null);
  let modalEl = $state<HTMLDivElement | null>(null);
  let triggerEl = $state<HTMLElement | null>(null);

  $effect(() => {
    onModalOpenChange?.(purgeModalOpen);
    return () => onModalOpenChange?.(false);
  });

  $effect(() => {
    const validIds = new Set(entries.map((entry) => entry.id));
    for (const id of [...selectedIds]) {
      if (!validIds.has(id)) {
        selectedIds.delete(id);
      }
    }
  });

  $effect(() => {
    if (purgeModalOpen && cancelBtnEl) {
      cancelBtnEl.focus();
    }
  });

  let retainedBytes = $derived(summarizeStagedQuarantine(entries).bytes);
  let missingEntriesCount = $derived(entries.filter((entry) => entry.status === "missing").length);
  let targetEntries = $derived(
    selectedIds.size > 0 ? entries.filter((entry) => selectedIds.has(entry.id)) : entries
  );
  let targetIds = $derived(targetEntries.map((entry) => entry.id));
  let targetBytes = $derived(summarizeStagedQuarantine(targetEntries).bytes);
  let missingTargetCount = $derived(
    targetEntries.filter((entry) => entry.status === "missing").length
  );

  let allSelected = $derived(entries.length > 0 && selectedIds.size === entries.length);
  let someSelected = $derived(selectedIds.size > 0 && selectedIds.size < entries.length);

  let purgeCtaLabel = $derived(
    selectedIds.size > 0
      ? t("quarantine.btnFreeSelected", {
          count: targetEntries.length,
          size: formatBinaryBytes(targetBytes, locale)
        })
      : t("quarantine.btnEmptyAll", { count: entries.length })
  );

  function openPurgeModal(event: MouseEvent) {
    triggerEl = event.currentTarget instanceof HTMLElement ? event.currentTarget : null;
    purgeModalError = null;
    onDismissError();
    purgeModalOpen = true;
  }

  function closePurgeModal() {
    if (purging) return;
    purgeModalOpen = false;
    purgeModalError = null;
    onDismissError();
    queueMicrotask(() => {
      triggerEl?.focus();
    });
  }

  function toggleAll(checked: boolean) {
    selectedIds.clear();
    if (checked) {
      for (const entry of entries) {
        selectedIds.add(entry.id);
      }
    }
  }

  function toggleOne(id: string, checked: boolean) {
    if (checked) selectedIds.add(id);
    else selectedIds.delete(id);
  }

  async function confirmPurge() {
    if (targetIds.length === 0 || purging) return;
    const purgedCount = targetEntries.length;
    const purgedBytes = targetBytes;
    purgeModalError = null;
    onDismissError();
    const res = await onPurge(targetIds);
    if (res.ok) {
      lastPurgeReceipt = { count: purgedCount, bytes: purgedBytes };
      selectedIds.clear();
      purgeModalOpen = false;
      queueMicrotask(() => {
        if (triggerEl?.isConnected) {
          triggerEl.focus();
        } else {
          receiptCloseBtnEl?.focus();
        }
      });
    } else {
      purgeModalError = res.error || errorMessage || t("quarantine.purgeErrorInline");
    }
  }

  function handleModalKeydown(event: KeyboardEvent) {
    if (event.key === "Escape" && !purging) {
      event.preventDefault();
      closePurgeModal();
      return;
    }
    if (event.key !== "Tab" || !modalEl) return;
    const focusables = Array.from(
      modalEl.querySelectorAll<HTMLElement>(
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

  function handleWindowKeydown(event: KeyboardEvent) {
    if (event.key === "Escape" && purgeModalOpen && !purging) {
      closePurgeModal();
    }
  }
</script>

<svelte:window onkeydown={handleWindowKeydown} />

{#snippet snapshotCallout()}
  {#if snapshotCount > 0}
    <div class="q-snapshots">
      <NoticeCallout
        tone="warn"
        title={t("quarantine.snapshotsCalloutTitle", { count: snapshotCount })}
      >
        <span>{t("quarantine.snapshotsCalloutBody")}</span>
        {#snippet actions()}
          <Button variant="subtle" onclick={onOpenSnapshots}>
            {t("quarantine.snapshotsViewBtn")}
          </Button>
        {/snippet}
      </NoticeCallout>
    </div>
  {/if}
{/snippet}

<section class="quarantine-wrap" aria-label={t("quarantine.aria")}>
  {#if errorMessage && !purgeModalOpen}
    <div class="q-error">
      <NoticeCallout tone="danger" role="alert">
        <span>{errorMessage}</span>
        {#snippet actions()}
          <Button variant="subtle" onclick={onDismissError}>
            {t("quarantine.btnClose")}
          </Button>
        {/snippet}
      </NoticeCallout>
    </div>
  {/if}

  {#if lastPurgeReceipt}
    <div class="q-snapshots">
      <NoticeCallout
        tone="ok"
        role="status"
        title={lastPurgeReceipt.count === 1
          ? t("quarantine.receiptTitleOne", {
              size: formatBinaryBytes(lastPurgeReceipt.bytes, locale)
            })
          : t("quarantine.receiptTitle", {
              count: lastPurgeReceipt.count,
              size: formatBinaryBytes(lastPurgeReceipt.bytes, locale)
            })}
      >
        <span>{t("quarantine.receiptBody")}</span>
        {#snippet actions()}
          {#if onRunVerificationScan}
            <Button variant="secondary" onclick={onRunVerificationScan}>
              {t("quarantine.receiptVerifyBtn")}
            </Button>
          {/if}
          {#if onOpenHistory}
            <Button variant="subtle" onclick={onOpenHistory}>
              {t("quarantine.receiptHistoryBtn")}
            </Button>
          {/if}
          <Button
            bind:element={receiptCloseBtnEl}
            variant="subtle"
            onclick={() => (lastPurgeReceipt = null)}
          >
            {t("quarantine.btnClose")}
          </Button>
        {/snippet}
      </NoticeCallout>
    </div>
  {/if}

  {#if entries.length === 0}
    {@render snapshotCallout()}
    <div class="q-empty">
      <p class="q-empty-title">{t("quarantine.emptyTitle")}</p>
      <p class="q-empty-sub">{t("quarantine.emptySub")}</p>
      {#if onGoToOverview}
        <div class="q-empty-action">
          <Button variant="secondary" onclick={onGoToOverview}>
            {t("quarantine.btnGoOverview")}
          </Button>
        </div>
      {/if}
    </div>
  {:else}
    <div class="q-banner">
      <div class="q-banner-text">
        <div class="q-banner-title">
          <strong>{t("quarantine.bannerCount", { count: entries.length })}</strong> ·
          {t("quarantine.bannerOccupying", { size: formatBinaryBytes(retainedBytes, locale) })}
          {#if selectedIds.size > 0}
            · <span class="mono">
              {t("quarantine.selectedCount", {
                count: targetEntries.length,
                size: formatBinaryBytes(targetBytes, locale)
              })}
            </span>
          {/if}
        </div>
        <div class="q-banner-sub">
          {t("quarantine.bannerSub")}
          {#if missingEntriesCount > 0}
            <span> · {t("quarantine.missingIncludedNote", { count: missingEntriesCount })}</span>
          {/if}
        </div>
      </div>
      <Button
        variant="danger"
        disabled={purging || targetIds.length === 0}
        onclick={openPurgeModal}
      >
        {purgeCtaLabel}
      </Button>
    </div>

    {@render snapshotCallout()}

    <div class="q-table-wrap">
      <table class="q-table" aria-label={t("quarantine.aria")}>
        <thead>
          <tr>
            <th class="col-check">
              <span class="sr-only">{t("list.colSelection")}</span>
              <Checkbox
                checked={allSelected}
                indeterminate={someSelected}
                ariaLabel={t("quarantine.selectAllAria")}
                onchange={toggleAll}
              />
            </th>
            <th class="col-size num">{t("list.colAllocated")}</th>
            <th class="col-path">{t("list.colPath")}</th>
            <th class="col-status">{t("quarantine.colStatus")}</th>
            <th class="col-actions">{t("quarantine.colActions")}</th>
          </tr>
        </thead>
        <tbody>
          {#each entries as entry (entry.id)}
            {@const isMissing = entry.status === "missing"}
            {@const isBusy = busyEntryId === entry.id}
            {@const isChecked = selectedIds.has(entry.id)}
            <tr class="q-row" class:is-selected={isChecked}>
              <td class="col-check">
                <Checkbox
                  checked={isChecked}
                  ariaLabel={t("quarantine.selectAria", {
                    path: shortenHomePath(entry.originalPath, homeDir)
                  })}
                  onchange={(checked) => toggleOne(entry.id, checked)}
                />
              </td>
              <td class="mono q-size num">
                {isMissing
                  ? t("quarantine.missingBytesNote")
                  : formatBinaryBytes(entry.allocatedBytes, locale)}
              </td>
              <td class="q-main">
                <div class="q-path mono" title={entry.originalPath}>
                  {shortenHomePath(entry.originalPath, homeDir)}
                </div>
                <div class="q-sub">
                  {t("quarantine.movedAt", {
                    category: formatCategoryLabel(entry.category, locale),
                    when: formatStagedAt(entry.stagedAt, Date.now(), locale)
                  })}
                </div>
              </td>
              <td class="q-status">
                {#if isMissing}
                  <ModeBadge tone="guided" label={t("quarantine.statusMissing")} />
                {:else}
                  <ModeBadge tone="neutral" label={t("quarantine.statusStaged")} />
                {/if}
              </td>
              <td class="q-actions">
                {#if isMissing}
                  <Button
                    variant="subtle"
                    disabled={isBusy || purging}
                    onclick={() => onPurge([entry.id])}
                  >
                    {t("quarantine.btnRemoveStale")}
                  </Button>
                {:else}
                  <Button
                    variant="subtle"
                    disabled={isBusy || purging}
                    onclick={() => onRestore(entry.id)}
                  >
                    {isBusy ? t("quarantine.btnRestoring") : t("quarantine.btnRestore")}
                  </Button>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
</section>

{#if purgeModalOpen}
  <div
    class="modal-backdrop"
    role="presentation"
    onclick={closePurgeModal}
  >
    <div
      bind:this={modalEl}
      class="modal"
      role="dialog"
      aria-modal="true"
      aria-labelledby="purge-modal-title"
      tabindex="-1"
      onclick={(e) => e.stopPropagation()}
      onkeydown={handleModalKeydown}
    >
      <h2 id="purge-modal-title">{t("quarantine.modalTitle")}</h2>
      <p>
        {targetEntries.length === 1
          ? t("quarantine.modalBodyOne", {
              size: formatBinaryBytes(targetBytes, locale)
            })
          : t("quarantine.modalBody", {
              count: targetEntries.length,
              size: formatBinaryBytes(targetBytes, locale)
            })}
        {#if missingTargetCount > 0}
          <span> {t("quarantine.missingIncludedNote", { count: missingTargetCount })}</span>
        {/if}
      </p>

      <div class="modal-paths">
        <div class="modal-paths-head">{t("quarantine.modalPathsHeading")}</div>
        <ul class="modal-paths-list mono">
          {#each targetEntries as entry (entry.id)}
            <li title={entry.originalPath}>
              <span>{shortenHomePath(entry.originalPath, homeDir)}</span>
              <span>
                {entry.status === "missing"
                  ? t("quarantine.missingBytesNote")
                  : formatBinaryBytes(entry.allocatedBytes, locale)}
              </span>
            </li>
          {/each}
        </ul>
      </div>

      <NoticeCallout tone="danger" role="alert">
        <span>{t("quarantine.modalWarn")}</span>
      </NoticeCallout>

      {#if purgeModalError}
        <NoticeCallout tone="danger" role="alert">
          <span>{purgeModalError}</span>
        </NoticeCallout>
      {/if}

      <div class="modal-actions">
        <Button
          bind:element={cancelBtnEl}
          variant="secondary"
          disabled={purging}
          onclick={closePurgeModal}
        >
          {t("quarantine.btnCancel")}
        </Button>
        <Button variant="danger" class="confirm-purge-cta" disabled={purging} onclick={confirmPurge}>
          {purging
            ? t("quarantine.btnPurging")
            : t("quarantine.btnPurgeConfirmCount", {
                count: targetEntries.length,
                size: formatBinaryBytes(targetBytes, locale)
              })}
        </Button>
      </div>
    </div>
  </div>
{/if}

<style>
  .quarantine-wrap {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-height: 0;
    background: var(--color-surface);
  }

  .q-error,
  .q-snapshots {
    padding: 10px 16px;
    border-bottom: 1px solid var(--color-border);
    background: var(--color-bg);
    flex-shrink: 0;
  }

  .q-banner {
    padding: 12px 16px;
    background: var(--color-warn-soft);
    border-bottom: 1px solid var(--color-warn-border);
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 16px;
    flex-shrink: 0;
  }

  .q-banner-text {
    min-width: 0;
  }

  .q-banner-title {
    font-size: var(--text-sm);
    color: var(--color-text);
  }

  .q-banner-sub {
    margin-top: 2px;
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
  }

  .q-empty {
    padding: 56px 24px;
    text-align: center;
    color: var(--color-text-secondary);
    max-width: 480px;
    margin: 0 auto;
  }

  .q-empty-title {
    margin: 0 0 6px;
    font-size: var(--text-md);
    font-weight: var(--font-weight-semibold);
    color: var(--color-text);
  }

  .q-empty-sub {
    margin: 0;
    font-size: var(--text-xs);
  }

  .q-empty-action {
    margin-top: 14px;
  }

  .q-table-wrap {
    flex: 1;
    overflow: auto;
    min-height: 0;
  }

  .q-table {
    width: 100%;
    border-collapse: collapse;
    table-layout: auto;
  }

  .q-table thead th {
    position: sticky;
    top: 0;
    z-index: 1;
    height: 34px;
    padding: 0 12px;
    background: var(--color-bg);
    border-bottom: 1px solid var(--color-border);
    font-size: var(--text-xs);
    font-weight: var(--font-weight-medium);
    color: var(--color-text-tertiary);
    text-align: left;
    white-space: nowrap;
  }

  .q-table thead th:first-child,
  .q-row td:first-child {
    padding-left: 16px;
  }

  .q-table thead th:last-child,
  .q-row td:last-child {
    padding-right: 16px;
  }

  .q-table th.num,
  .q-table td.num {
    text-align: right;
    white-space: nowrap;
  }

  .col-check {
    width: 40px;
  }

  .col-size {
    width: 104px;
  }

  .col-status,
  .col-actions,
  .q-status,
  .q-actions {
    width: 1%;
    white-space: nowrap;
  }

  .q-row {
    transition: background-color 120ms ease-out;
  }

  .q-row td {
    padding: 10px 12px;
    border-bottom: 1px solid var(--color-border);
    vertical-align: middle;
  }

  .q-row:hover td {
    background: var(--color-subtle);
  }

  .q-row.is-selected td {
    background: var(--color-primary-soft);
  }

  .q-size {
    font-weight: var(--font-weight-semibold);
    font-size: var(--text-sm);
    color: var(--color-text);
  }

  .q-main {
    min-width: 0;
    max-width: 0;
    width: 100%;
  }

  .q-path {
    font-size: var(--text-xs);
    color: var(--color-text);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    user-select: text;
  }

  .q-sub {
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    margin-top: 2px;
  }

  .q-status {
    text-align: right;
  }

  .q-actions {
    text-align: right;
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

  .modal-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.42);
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 20px;
    z-index: 40;
  }

  .modal {
    width: 100%;
    max-width: 500px;
    background: var(--color-surface);
    border-radius: var(--radius-lg);
    padding: 18px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    box-shadow: var(--shadow-modal);
  }

  .modal h2 {
    margin: 0;
    font-size: var(--text-lg);
    font-weight: var(--font-weight-semibold);
    letter-spacing: var(--tracking-heading);
    color: var(--color-text);
  }

  .modal p {
    margin: 0;
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
    line-height: var(--leading-normal);
  }

  .modal-paths {
    border: 1px solid var(--color-border);
    border-radius: var(--radius-md);
    background: var(--color-bg);
    padding: 8px 10px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .modal-paths-head {
    font-size: var(--text-xs);
    font-weight: var(--font-weight-semibold);
    color: var(--color-text-tertiary);
  }

  .modal-paths-list {
    list-style: none;
    margin: 0;
    padding: 0;
    max-height: 120px;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: var(--text-xs);
    color: var(--color-text);
    user-select: text;
  }

  .modal-paths-list li {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 12px;
  }

  .modal-paths-list li span:first-child {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    min-width: 0;
  }

  .modal-paths-list li span:last-child {
    color: var(--color-text-secondary);
    flex-shrink: 0;
  }

  .modal-actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 4px;
  }

  .modal-actions :global(.confirm-purge-cta) {
    min-width: 136px;
  }

  @media (prefers-reduced-motion: reduce) {
    .q-row {
      transition: none;
    }
  }
</style>
