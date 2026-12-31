<script lang="ts">
  import { Button, CommandRow, ModeBadge, NoticeCallout } from "../design-system";
  import {
    formatActionModeLabel,
    formatAgeDays,
    formatBinaryBytes,
    formatCategoryLabel,
    formatObservationHint,
    formatRiskLabel,
    formatStatusShort,
    hasSharedApfsBlocks,
    isAttentionStatus,
    isMeaningfullySparse,
    parseInlineCode,
    sharedApfsBytes
  } from "../lib/format";
  import {
    getGuidedCommands,
    isCriticalProtected,
    isVirtualDiskItem,
    resolveObservationNotice
  } from "../lib/notices";
  import { translate, type MessageKey } from "../lib/i18n";
  import type { Locale, Observation } from "../lib/types";

  interface Props {
    locale: Locale;
    observation: Observation | null;
    retryingPath: string | null;
    stagingBusy: boolean;
    hiddenByFilter?: boolean;
    onStage: (paths: string[]) => void;
    onCopyCommand: (command: string) => Promise<boolean> | boolean;
    onCopyPath?: (path: string) => Promise<boolean> | boolean;
    onReveal: (path: string) => void;
    onRetry: (path: string, budgetSeconds: number) => void;
    onDrill: (path: string) => void;
  }

  let {
    locale,
    observation,
    retryingPath,
    stagingBusy,
    hiddenByFilter = false,
    onStage,
    onCopyCommand,
    onCopyPath,
    onReveal,
    onRetry,
    onDrill
  }: Props = $props();

  let pathCopied = $state(false);
  let pathCopyTimer: ReturnType<typeof setTimeout> | null = null;

  async function handleCopyPathClick(path: string) {
    if (!onCopyPath) return;
    const ok = await onCopyPath(path);
    if (ok) {
      if (pathCopyTimer) clearTimeout(pathCopyTimer);
      pathCopied = true;
      pathCopyTimer = setTimeout(() => {
        pathCopied = false;
        pathCopyTimer = null;
      }, 1800);
    }
  }

  $effect(() => {
    return () => {
      if (pathCopyTimer) clearTimeout(pathCopyTimer);
    };
  });

  const t = (key: MessageKey, params?: Record<string, string | number>) =>
    translate(locale, key, params);

  let isSparse = $derived(observation != null && isMeaningfullySparse(observation, locale));
  let sharedBlocks = $derived(observation != null && hasSharedApfsBlocks(observation));
  let sharedBytes = $derived(observation != null ? sharedApfsBytes(observation) : 0);

  let ageLabel = $derived(
    observation && observation.modTimeUnix > 0
      ? formatAgeDays(observation.modTimeUnix, Date.now(), locale)
      : ""
  );

  let critical = $derived(observation != null && isCriticalProtected(observation));
  let notice = $derived(observation ? resolveObservationNotice(observation, locale) : null);
  let isVmDisk = $derived(observation != null && isVirtualDiskItem(observation));
  let guidedCommands = $derived(observation ? getGuidedCommands(observation) : []);
</script>

{#snippet richText(text: string)}
  {#each parseInlineCode(text) as seg, i (i)}
    {#if seg.code}
      <code class="inline-code mono">{seg.text}</code>
    {:else}
      {seg.text}
    {/if}
  {/each}
{/snippet}

<aside class="inspector" aria-label={t("insp.aria")}>
  {#if !observation}
    <div class="insp-empty">
      <p>{t("insp.empty")}</p>
    </div>
  {:else}
    {@const obs = observation}
    {@const needsAttention = isAttentionStatus(obs.status)}
    {@const isRetrying = retryingPath === obs.path}

    <div class="insp-scroll">
      <div class="insp-header">
        <div class="insp-title-row">
          <h2 class="insp-title">{formatCategoryLabel(obs.category, locale)}</h2>
          <div class="insp-badges">
            {#if critical}
              <ModeBadge tone="protected" label={t("list.tagDoNotDelete")} />
            {:else if obs.actionMode === "quarantine" && obs.eligible}
              <ModeBadge tone="reversible" label={t("list.tagReversible")} />
            {:else if obs.actionMode === "guided"}
              <ModeBadge tone="guided" label={t("list.tagGuided")} />
            {:else}
              <ModeBadge tone="neutral" label={t("list.tagReadOnly")} />
            {/if}
          </div>
        </div>

        {#if hiddenByFilter}
          <div class="filter-hidden-note">{t("insp.hiddenByFilter")}</div>
        {/if}

        <div class="insp-hero-wrap">
          <span class="insp-hero-label">
            {isVmDisk ? t("insp.allocatedBlocksLabel") : t("insp.allocatedLabel")}
          </span>
          <div class="insp-hero mono" class:warn-val={needsAttention}>
            {needsAttention
              ? formatStatusShort(obs.status, locale)
              : formatBinaryBytes(obs.allocatedBytes, locale)}
          </div>
        </div>

        <div class="insp-path-row">
          <div class="insp-path mono" title={obs.path}>{obs.path}</div>
          {#if onCopyPath}
            <button
              type="button"
              class="path-copy-btn"
              class:is-copied={pathCopied}
              aria-label={t("history.copyPathAria", { path: obs.path })}
              onclick={() => handleCopyPathClick(obs.path)}
            >
              {pathCopied ? t("insp.btnCopied") : t("insp.btnCopyPath")}
            </button>
          {/if}
        </div>
      </div>

      <dl class="kv-list">
        <div class="kv-row">
          <dt>{t("insp.privateLabel")}</dt>
          <dd class="mono" class:warn-val={sharedBlocks}>
            {needsAttention
              ? "—"
              : obs.privateBytes != null
                ? formatBinaryBytes(obs.privateBytes, locale)
                : "—"}
          </dd>
        </div>

        <div class="kv-row">
          <dt>{isVmDisk ? t("insp.logicalLimitLabel") : t("insp.logicalLabel")}</dt>
          <dd class="mono">
            {obs.logicalBytes != null ? formatBinaryBytes(obs.logicalBytes, locale) : "—"}
          </dd>
        </div>

        <div class="kv-row">
          <dt>{t("insp.riskLabel")}</dt>
          <dd class:danger-val={critical}>{formatRiskLabel(obs.risk, locale)}</dd>
        </div>

        <div class="kv-row">
          <dt>{t("insp.modeLabel")}</dt>
          <dd>{formatActionModeLabel(obs.actionMode, locale)}</dd>
        </div>
      </dl>

      {#if (obs.app && obs.app !== "—") || ageLabel || obs.hardLinks > 1 || obs.status === "partial"}
        <div class="meta-line">
          {#if obs.app && obs.app !== "—"}
            <span>{obs.app}</span>
          {/if}
          {#if ageLabel}
            <span>{t("insp.modified", { age: ageLabel })}</span>
          {/if}
          {#if obs.hardLinks > 1}
            <span>{t("insp.hardLinks", { count: obs.hardLinks })}</span>
          {/if}
          {#if obs.status === "partial"}
            <span class="warn-val">{t("insp.partialMeasure")}</span>
          {/if}
        </div>
      {/if}

      {#if notice}
        <NoticeCallout
          tone={notice.severity === "danger"
            ? "danger"
            : notice.severity === "warn"
              ? "warn"
              : "neutral"}
        >
          <div class="notice-inline-title"><strong>{@render richText(notice.title)}</strong></div>
          <div>{@render richText(notice.reason)}</div>
          {#if notice.safeAlternative}
            <div>
              <strong>{t("insp.safeAlternativeLabel")}</strong> {@render richText(notice.safeAlternative)}
            </div>
          {/if}
        </NoticeCallout>
      {/if}

      {#if obs.status === "permission_denied"}
        <NoticeCallout tone="warn" title={t("insp.tccTitle")}>
          <div>{t("insp.tccBody")}</div>
        </NoticeCallout>
      {/if}

      {#if obs.actionMode === "guided" && guidedCommands.length > 0}
        <div class="cmd-wrap">
          <div class="cmd-label">
            {guidedCommands.length > 1 ? t("insp.guidedCmdsLabel") : t("insp.guidedCmdLabel")}
          </div>
          <div class="cmd-list">
            {#each guidedCommands as cmd (cmd)}
              <CommandRow
                command={cmd}
                copyLabel={t("insp.btnCopyCmd")}
                copiedLabel={t("insp.btnCopied")}
                copyFailedLabel={t("insp.btnCopyFailed")}
                copyAriaLabel={t("insp.copyCmdAria", { command: cmd })}
                onCopy={onCopyCommand}
              />
            {/each}
          </div>
        </div>
      {/if}

      {#if !notice?.safeAlternative}
        <NoticeCallout tone="neutral">
          <div>
            <strong>{t("insp.guidanceLabel")}</strong> {@render richText(formatObservationHint(obs, locale))}
          </div>
        </NoticeCallout>
      {/if}

      {#if isSparse || sharedBlocks}
        <p class="apfs-inline-hint">
          {#if isSparse}
            {isVmDisk
              ? t("insp.sparseVmDetail", {
                  logical: formatBinaryBytes(obs.logicalBytes, locale),
                  allocated: formatBinaryBytes(obs.allocatedBytes, locale)
                })
              : t("insp.sparseDetail", {
                  logical: formatBinaryBytes(obs.logicalBytes, locale),
                  allocated: formatBinaryBytes(obs.allocatedBytes, locale)
                })}
          {:else}
            {t("insp.sharedApfsDetail", {
              shared: formatBinaryBytes(sharedBytes, locale),
              allocated: formatBinaryBytes(obs.allocatedBytes, locale),
              private: formatBinaryBytes(obs.privateBytes, locale)
            })}
          {/if}
        </p>
      {/if}

      {#key obs.path}
        <details class="apfs-details">
          <summary>{t("insp.technicalDetails")}</summary>
        <div class="apfs-details-body">
          {#if obs.detail}
            <p>{obs.detail}</p>
          {/if}
          {#if isSparse}
            <p>
              {isVmDisk
                ? t("insp.sparseVmDetail", {
                    logical: formatBinaryBytes(obs.logicalBytes, locale),
                    allocated: formatBinaryBytes(obs.allocatedBytes, locale)
                  })
                : t("insp.sparseDetail", {
                    logical: formatBinaryBytes(obs.logicalBytes, locale),
                    allocated: formatBinaryBytes(obs.allocatedBytes, locale)
                  })}
            </p>
          {/if}
          {#if sharedBlocks}
            <p>
              {t("insp.sharedApfsDetail", {
                shared: formatBinaryBytes(sharedBytes, locale),
                allocated: formatBinaryBytes(obs.allocatedBytes, locale),
                private: formatBinaryBytes(obs.privateBytes, locale)
              })}
            </p>
          {/if}
          <p>{t("insp.apfsNote")}</p>
          <ul class="glossary-list">
            <li>{t("insp.glossaryAllocated")}</li>
            <li>{t("insp.glossaryPrivate")}</li>
            <li>{t("insp.glossaryLogical")}</li>
            {#if obs.status === "permission_denied"}
              <li>{t("insp.glossaryTcc")}</li>
            {/if}
          </ul>
        </div>
      </details>
      {/key}
    </div>

    <div class="insp-actions">
      {#if obs.status === "timeout" || obs.status === "not_scanned" || obs.status === "cancelled"}
        <Button variant="primary" disabled={isRetrying} onclick={() => onRetry(obs.path, 120)}>
          {isRetrying ? t("insp.btnRetrying") : t("insp.btnRetry")}
        </Button>
        <Button variant="secondary" onclick={() => onReveal(obs.path)}>
          {t("insp.btnReveal")}
        </Button>
      {:else if obs.status === "permission_denied"}
        <div class="insp-status-strip">
          <strong>{t("insp.permReadOnlyTitle")}</strong> {t("insp.permReadOnlyBody")}
        </div>
        <Button variant="secondary" disabled={isRetrying} onclick={() => onRetry(obs.path, 120)}>
          {isRetrying ? t("insp.btnRetrying") : t("insp.btnRetry")}
        </Button>
        <Button variant="secondary" onclick={() => onReveal(obs.path)}>
          {t("insp.btnReveal")}
        </Button>
      {:else if obs.actionMode === "quarantine" && obs.eligible}
        <Button variant="primary" disabled={stagingBusy} onclick={() => onStage([obs.path])}>
          {stagingBusy ? t("insp.btnStaging") : t("insp.btnStage")}
        </Button>
        <div class="insp-action-row">
          {#if obs.canDrill}
            <Button variant="secondary" onclick={() => onDrill(obs.path)}>
              {t("insp.btnExploreChildren")}
            </Button>
          {/if}
          <Button variant="secondary" onclick={() => onReveal(obs.path)}>
            {t("insp.btnReveal")}
          </Button>
        </div>
      {:else if obs.actionMode === "guided"}
        <div class="insp-action-row">
          {#if obs.canDrill}
            <Button variant="secondary" onclick={() => onDrill(obs.path)}>
              {t("insp.btnExploreChildren")}
            </Button>
          {/if}
          <Button variant="secondary" onclick={() => onReveal(obs.path)}>
            {t("insp.btnReveal")}
          </Button>
        </div>
      {:else}
        <div class="insp-status-strip">
          <strong>{t("insp.protectedReadOnlyTitle")}</strong> {t("insp.protectedReadOnlyBody")}
        </div>
        <div class="insp-action-row">
          {#if obs.canDrill}
            <Button variant="secondary" onclick={() => onDrill(obs.path)}>
              {t("insp.btnExploreChildren")}
            </Button>
          {/if}
          <Button variant="secondary" onclick={() => onReveal(obs.path)}>
            {t("insp.btnReveal")}
          </Button>
        </div>
      {/if}
    </div>
  {/if}
</aside>

<style>
  .inspector {
    background: var(--color-bg);
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    overflow: hidden;
  }

  .insp-scroll {
    flex: 1;
    overflow-y: auto;
    padding: var(--spacing-4);
    display: flex;
    flex-direction: column;
    gap: 12px;
    min-height: 0;
  }

  .insp-empty {
    color: var(--color-text-secondary);
    font-size: var(--text-xs);
    padding: var(--spacing-4);
  }

  .insp-empty p {
    margin: 0;
  }

  .insp-header {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .insp-title-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }

  .insp-badges {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-shrink: 0;
  }

  .insp-title {
    font-size: var(--text-md);
    font-weight: var(--font-weight-semibold);
    letter-spacing: var(--tracking-heading);
    margin: 0;
    word-break: break-word;
    color: var(--color-text);
  }

  .insp-hero-wrap {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .insp-hero-label {
    font-size: var(--text-xs);
    color: var(--color-text-tertiary);
  }

  .insp-hero {
    font-size: var(--text-xl);
    font-weight: var(--font-weight-semibold);
    letter-spacing: var(--tracking-hero);
    line-height: var(--leading-tight);
    color: var(--color-text);
  }

  .insp-path-row {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 8px;
  }

  .insp-path {
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
    word-break: break-all;
    user-select: text;
    line-height: var(--leading-normal);
    flex: 1;
    min-width: 0;
  }

  .path-copy-btn {
    border: 1px solid var(--color-border);
    background: var(--color-surface);
    color: var(--color-text-secondary);
    font-family: var(--font-ui);
    font-size: var(--text-xs);
    font-weight: var(--font-weight-medium);
    min-height: 24px;
    padding: 0 8px;
    border-radius: var(--radius-sm);
    cursor: pointer;
    flex-shrink: 0;
    white-space: nowrap;
  }

  .path-copy-btn:hover {
    background: var(--color-subtle);
    color: var(--color-text);
  }

  .path-copy-btn.is-copied {
    background: var(--color-ok-soft);
    border-color: transparent;
    color: var(--color-ok);
  }

  .filter-hidden-note {
    font-size: var(--text-xs);
    font-weight: var(--font-weight-medium);
    color: var(--color-warn);
  }

  .apfs-inline-hint {
    margin: 0;
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
    line-height: var(--leading-normal);
  }

  .kv-list {
    margin: 0;
    border-top: 1px solid var(--color-border);
    border-bottom: 1px solid var(--color-border);
  }

  .kv-row {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 12px;
    padding: 6px 0;
    border-bottom: 1px solid var(--color-border);
    font-size: var(--text-xs);
  }

  .kv-row:last-child {
    border-bottom: 0;
  }

  .kv-row dt {
    color: var(--color-text-tertiary);
    flex-shrink: 0;
  }

  .kv-row dd {
    margin: 0;
    font-weight: var(--font-weight-semibold);
    color: var(--color-text);
    text-align: right;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .warn-val {
    color: var(--color-warn);
  }

  .danger-val {
    color: var(--color-danger-text);
  }

  .meta-line {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    font-size: var(--text-xs);
    color: var(--color-text-tertiary);
  }

  .cmd-wrap {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .cmd-label {
    font-size: var(--text-xs);
    font-weight: var(--font-weight-semibold);
    letter-spacing: var(--tracking-caps);
    text-transform: uppercase;
    color: var(--color-text-tertiary);
  }

  .cmd-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .apfs-details {
    border-top: 1px solid var(--color-border);
    padding-top: 8px;
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
  }

  .apfs-details summary {
    cursor: pointer;
    font-weight: var(--font-weight-medium);
    color: var(--color-text-tertiary);
    user-select: none;
  }

  .apfs-details summary:hover {
    color: var(--color-text);
  }

  .apfs-details-body {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding-top: 8px;
    line-height: var(--leading-normal);
    user-select: text;
  }

  .apfs-details-body p {
    margin: 0;
  }

  .glossary-list {
    margin: 2px 0 0;
    padding-left: 16px;
    display: flex;
    flex-direction: column;
    gap: 3px;
    color: var(--color-text-tertiary);
  }

  .inline-code {
    font-size: var(--text-xs);
    background: var(--color-subtle);
    color: var(--color-text);
    padding: 0 4px;
    border-radius: var(--radius-sm);
    overflow-wrap: anywhere;
  }

  .notice-inline-title {
    color: var(--color-text);
  }

  .insp-actions {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 12px var(--spacing-4);
    border-top: 1px solid var(--color-border);
    background: var(--color-surface);
    flex-shrink: 0;
  }

  .insp-status-strip {
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
    line-height: var(--leading-normal);
  }

  .insp-status-strip strong {
    color: var(--color-text);
  }

  .insp-action-row {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  .insp-action-row :global(.btn) {
    flex: 1;
  }
</style>
