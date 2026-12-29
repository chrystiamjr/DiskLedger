<script lang="ts">
  import {
    formatActionModeLabel,
    formatAgeDays,
    formatBinaryBytes,
    formatCategoryLabel,
    formatObservationHint,
    formatRiskLabel,
    formatStatusShort,
    getAiModelNotice,
    getCriticalWarning,
    getGuidedCommands,
    getRuntimeNotice,
    hasSharedApfsBlocks,
    isAttentionStatus,
    isMeaningfullySparse,
    isVirtualDiskItem,
    sharedApfsBytes
  } from "../lib/format";
  import { translate, type MessageKey } from "../lib/i18n";
  import type { Locale, Observation } from "../lib/types";

  interface Props {
    locale: Locale;
    observation: Observation | null;
    retryingPath: string | null;
    stagingBusy: boolean;
    onStage: (paths: string[]) => void;
    onCopyCommand: (command: string) => void;
    onReveal: (path: string) => void;
    onRetry: (path: string, budgetSeconds: number) => void;
    onDrill: (path: string) => void;
  }

  let {
    locale,
    observation,
    retryingPath,
    stagingBusy,
    onStage,
    onCopyCommand,
    onReveal,
    onRetry,
    onDrill
  }: Props = $props();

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

  let criticalWarning = $derived(observation ? getCriticalWarning(observation, locale) : null);
  let aiModelNotice = $derived(observation ? getAiModelNotice(observation, locale) : null);
  let runtimeNotice = $derived(observation ? getRuntimeNotice(observation, locale) : null);
  let isVmDisk = $derived(observation != null && isVirtualDiskItem(observation));
  let guidedCommands = $derived(observation ? getGuidedCommands(observation) : []);
</script>

<aside class="inspector" aria-label={t("insp.aria")}>
  {#if !observation}
    <div class="insp-empty">
      <p>{t("insp.empty")}</p>
    </div>
  {:else}
    {@const obs = observation}
    {@const needsAttention = isAttentionStatus(obs.status)}
    {@const isRetrying = retryingPath === obs.path}

    <div class="insp-header">
      <h2 class="insp-title">{formatCategoryLabel(obs.category, locale)}</h2>
      <div class="insp-badges">
        {#if criticalWarning}
          <span class="tag danger">{t("list.tagDoNotDelete")}</span>
        {/if}
        {#if obs.app && obs.app !== "—"}
          <span class="tag">{obs.app}</span>
        {/if}
      </div>
    </div>

    <div class="insp-path" title={obs.path}>{obs.path}</div>

    <div class="kv-grid">
      <div class="kv">
        <div class="kv-label">
          {isVmDisk ? t("insp.allocatedBlocksLabel") : t("insp.allocatedLabel")}
        </div>
        <div class="kv-val mono" class:warn-val={needsAttention}>
          {needsAttention
            ? formatStatusShort(obs.status, locale)
            : formatBinaryBytes(obs.allocatedBytes, locale)}
        </div>
      </div>

      <div class="kv">
        <div class="kv-label">{t("insp.privateLabel")}</div>
        <div class="kv-val mono" class:warn-val={sharedBlocks}>
          {needsAttention
            ? "—"
            : obs.privateBytes != null
              ? formatBinaryBytes(obs.privateBytes, locale)
              : "—"}
        </div>
      </div>

      <div class="kv kv-wide">
        <div class="kv-label">
          {isVmDisk ? t("insp.logicalLimitLabel") : t("insp.logicalLabel")}
        </div>
        <div class="kv-val mono">
          {obs.logicalBytes != null ? formatBinaryBytes(obs.logicalBytes, locale) : "—"}
        </div>
      </div>

      <div class="kv">
        <div class="kv-label">{t("insp.riskLabel")}</div>
        <div class="kv-val" class:danger-val={criticalWarning != null}>
          {formatRiskLabel(obs.risk, locale)}
        </div>
      </div>

      <div class="kv">
        <div class="kv-label">{t("insp.modeLabel")}</div>
        <div class="kv-val">{formatActionModeLabel(obs.actionMode, locale)}</div>
      </div>
    </div>

    {#if ageLabel || obs.hardLinks > 1 || obs.status === "partial"}
      <div class="meta-line">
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

    {#if criticalWarning}
      <div class="callout danger">
        <div><strong>{criticalWarning.title}</strong></div>
        <div class="callout-detail">{criticalWarning.reason}</div>
        {#if criticalWarning.safeAlternative}
          <div class="callout-detail">
            <strong>{t("insp.safeAlternativeLabel")}</strong> {criticalWarning.safeAlternative}
          </div>
        {/if}
      </div>
    {/if}

    {#if aiModelNotice}
      <div class="callout" class:danger={aiModelNotice.severity === "danger"} class:warn={aiModelNotice.severity === "warn"}>
        <div><strong>{aiModelNotice.title}</strong></div>
        <div class="callout-detail">{aiModelNotice.reason}</div>
        <div class="callout-detail">
          <strong>{t("insp.safeAlternativeLabel")}</strong> {aiModelNotice.safeAlternative}
        </div>
      </div>
    {/if}

    {#if runtimeNotice}
      <div
        class="callout"
        class:danger={runtimeNotice.severity === "danger"}
        class:warn={runtimeNotice.severity === "warn"}
      >
        <div><strong>{runtimeNotice.title}</strong></div>
        <div class="callout-detail">{runtimeNotice.reason}</div>
        <div class="callout-detail">
          <strong>{t("insp.safeAlternativeLabel")}</strong> {runtimeNotice.safeAlternative}
        </div>
      </div>
    {/if}

    {#if obs.status === "permission_denied"}
      <div class="callout warn">
        <strong>{t("insp.tccTitle")}</strong> {t("insp.tccBody")}
      </div>
    {/if}

    <div class="callout">
      <div><strong>{t("insp.guidanceLabel")}</strong> {formatObservationHint(obs, locale)}</div>
      {#if obs.detail}
        <div class="callout-detail">{obs.detail}</div>
      {/if}
      {#if isSparse}
        <div class="callout-detail">
          {isVmDisk
            ? t("insp.sparseVmDetail", {
                logical: formatBinaryBytes(obs.logicalBytes, locale),
                allocated: formatBinaryBytes(obs.allocatedBytes, locale)
              })
            : t("insp.sparseDetail", {
                logical: formatBinaryBytes(obs.logicalBytes, locale),
                allocated: formatBinaryBytes(obs.allocatedBytes, locale)
              })}
        </div>
      {/if}
      {#if sharedBlocks}
        <div class="callout-detail">
          {t("insp.sharedApfsDetail", {
            shared: formatBinaryBytes(sharedBytes, locale),
            allocated: formatBinaryBytes(obs.allocatedBytes, locale),
            private: formatBinaryBytes(obs.privateBytes, locale)
          })}
        </div>
      {/if}
      <div class="callout-detail">{t("insp.apfsNote")}</div>
    </div>

    {#if obs.actionMode === "guided" && guidedCommands.length > 0}
      <div class="cmd-wrap">
        <div class="cmd-label">
          {guidedCommands.length > 1 ? t("insp.guidedCmdsLabel") : t("insp.guidedCmdLabel")}
        </div>
        {#if guidedCommands.length === 1}
          <div class="cmd-box">{guidedCommands[0]}</div>
        {:else}
          <div class="cmd-list">
            {#each guidedCommands as cmd (cmd)}
              <div class="cmd-row">
                <div class="cmd-box">{cmd}</div>
                <button
                  type="button"
                  class="btn btn-cmd-copy"
                  aria-label={t("insp.copyCmdAria", { command: cmd })}
                  onclick={() => onCopyCommand(cmd)}
                >
                  {t("insp.btnCopyCmd")}
                </button>
              </div>
            {/each}
          </div>
        {/if}
      </div>
    {/if}

    <div class="insp-actions">
      {#if obs.status === "timeout" || obs.status === "not_scanned" || obs.status === "cancelled"}
        <button
          type="button"
          class="btn btn-primary"
          disabled={isRetrying}
          onclick={() => onRetry(obs.path, 120)}
        >
          {isRetrying ? t("insp.btnRetrying") : t("insp.btnRetry")}
        </button>
      {:else if obs.status === "permission_denied"}
        <div class="callout">
          <strong>{t("insp.permReadOnlyTitle")}</strong> {t("insp.permReadOnlyBody")}
        </div>
      {:else if obs.actionMode === "quarantine" && obs.eligible}
        {#if obs.canDrill}
          <button type="button" class="btn" onclick={() => onDrill(obs.path)}>
            {t("insp.btnExploreChildren")}
          </button>
        {/if}
        <button
          type="button"
          class="btn btn-primary"
          disabled={stagingBusy}
          onclick={() => onStage([obs.path])}
        >
          {stagingBusy ? t("insp.btnStaging") : t("insp.btnStage")}
        </button>
        <button type="button" class="btn" onclick={() => onReveal(obs.path)}>
          {t("insp.btnReveal")}
        </button>
      {:else if obs.actionMode === "guided"}
        {#if guidedCommands.length === 1}
          <button
            type="button"
            class="btn btn-primary"
            onclick={() => onCopyCommand(guidedCommands[0])}
          >
            {t("insp.btnCopyCmd")}
          </button>
        {/if}
        <button type="button" class="btn" onclick={() => onReveal(obs.path)}>
          {t("insp.btnReveal")}
        </button>
      {:else}
        <div class="callout">
          <strong>{t("insp.protectedReadOnlyTitle")}</strong> {t("insp.protectedReadOnlyBody")}
        </div>
      {/if}
    </div>
  {/if}
</aside>

<style>
  .inspector {
    padding: 16px;
    background: var(--canvas);
    display: flex;
    flex-direction: column;
    gap: 12px;
    min-width: 0;
    min-height: 0;
    overflow-y: auto;
  }

  .insp-empty {
    color: var(--text-secondary);
    font-size: 12.5px;
    padding-top: 8px;
  }

  .insp-empty p {
    margin: 0;
  }

  .insp-header {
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
    font-size: 14px;
    font-weight: 600;
    margin: 0;
    word-break: break-word;
    color: var(--text-primary);
  }

  .insp-path {
    font-family: var(--font-mono);
    font-size: 11.5px;
    color: var(--text-secondary);
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 7px 9px;
    word-break: break-all;
    user-select: text;
  }

  .kv-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
  }

  .kv {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 8px 10px;
    min-width: 0;
  }

  .kv-wide {
    grid-column: 1 / -1;
  }

  .kv-label {
    font-size: 11px;
    color: var(--text-tertiary);
  }

  .kv-val {
    font-size: 13px;
    font-weight: 600;
    margin-top: 2px;
    color: var(--text-primary);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .warn-val {
    color: var(--warn);
  }

  .danger-val {
    color: var(--danger);
  }

  .meta-line {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    font-size: 11.5px;
    color: var(--text-secondary);
  }

  .callout-detail {
    margin-top: 6px;
  }

  .cmd-wrap {
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .cmd-label {
    font-size: 11px;
    color: var(--text-tertiary);
  }

  .cmd-box {
    font-family: var(--font-mono);
    font-size: 11.5px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 8px 10px;
    color: var(--text-primary);
    word-break: break-all;
    user-select: text;
    flex: 1;
    min-width: 0;
  }

  .cmd-list {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .cmd-row {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .btn-cmd-copy {
    flex-shrink: 0;
    font-size: 11px;
    padding: 5px 8px;
  }

  .insp-actions {
    display: flex;
    flex-direction: column;
    gap: 8px;
    margin-top: auto;
    padding-top: 10px;
    border-top: 1px solid var(--border);
  }
</style>
