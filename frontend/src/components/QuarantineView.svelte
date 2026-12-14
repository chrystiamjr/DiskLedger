<script lang="ts">
  import {
    formatBinaryBytes,
    formatCategoryLabel,
    formatStagedAt,
    shortenHomePath
  } from "../lib/format";
  import type { QuarantineEntry } from "../lib/types";

  interface Props {
    entries: QuarantineEntry[];
    homeDir: string;
    busyEntryId: string | null;
    purging: boolean;
    errorMessage: string | null;
    onRestore: (entryId: string) => void;
    onPurge: (entryIds: string[]) => Promise<void> | void;
    onDismissError: () => void;
  }

  let {
    entries,
    homeDir,
    busyEntryId,
    purging,
    errorMessage,
    onRestore,
    onPurge,
    onDismissError
  }: Props = $props();

  let purgeModalOpen = $state(false);

  let stagedEntries = $derived(entries.filter((e) => e.status === "staged"));
  let retainedBytes = $derived(
    stagedEntries.reduce((sum, entry) => sum + (entry.allocatedBytes || 0), 0)
  );
  let allIds = $derived(entries.map((entry) => entry.id));

  async function confirmPurge() {
    if (allIds.length === 0 || purging) return;
    await onPurge(allIds);
    purgeModalOpen = false;
  }

  function handleWindowKeydown(event: KeyboardEvent) {
    if (event.key === "Escape" && purgeModalOpen && !purging) {
      purgeModalOpen = false;
    }
  }
</script>

<svelte:window onkeydown={handleWindowKeydown} />

<section class="quarantine-wrap" aria-label="Quarentena reversível">
  {#if errorMessage}
    <div class="q-error" role="alert">
      <div class="callout danger q-error-inner">
        <span>{errorMessage}</span>
        <button type="button" class="btn btn-subtle" onclick={onDismissError}>Fechar</button>
      </div>
    </div>
  {/if}

  {#if entries.length === 0}
    <div class="q-empty">
      <p class="q-empty-title">Quarentena vazia.</p>
      <p class="q-empty-sub">
        Itens movidos da Visão Geral ou de Dumps .hprof aparecem aqui primeiro — reversíveis com 1 clique antes de liberar espaço real em disco.
      </p>
    </div>
  {:else}
    <div class="q-banner">
      <div class="q-banner-text">
        <div class="q-banner-title">
          <strong>{entries.length} item(ns) na quarentena</strong> ·
          <span class="mono">{formatBinaryBytes(retainedBytes)}</span> ainda ocupando disco
        </div>
        <div class="q-banner-sub">
          Enquanto estiverem aqui, todos os itens continuam ocupando espaço e podem ser restaurados ao caminho original com 1 clique. Para liberar espaço real, confirme o esvaziamento.
        </div>
      </div>
      <button
        type="button"
        class="btn btn-danger"
        disabled={purging || allIds.length === 0}
        onclick={() => (purgeModalOpen = true)}
      >
        Liberar espaço real…
      </button>
    </div>

    <div class="q-rows">
      {#each entries as entry (entry.id)}
        {@const isMissing = entry.status === "missing"}
        {@const isBusy = busyEntryId === entry.id}
        <div class="q-row">
          <div class="mono q-size">{formatBinaryBytes(entry.allocatedBytes)}</div>

          <div class="q-main">
            <div class="q-path" title={entry.originalPath}>
              {shortenHomePath(entry.originalPath, homeDir)}
            </div>
            <div class="q-sub">
              {formatCategoryLabel(entry.category)} · movido {formatStagedAt(entry.stagedAt)}
            </div>
          </div>

          <div class="q-status">
            {#if isMissing}
              <span class="tag">Ausente no disco</span>
            {:else}
              <span class="tag warn">Ainda em disco</span>
            {/if}
          </div>

          <div class="q-actions">
            {#if !isMissing}
              <button
                type="button"
                class="btn btn-subtle"
                disabled={isBusy || purging}
                onclick={() => onRestore(entry.id)}
              >
                {isBusy ? "Restaurando…" : "Restaurar"}
              </button>
            {/if}
          </div>
        </div>
      {/each}
    </div>
  {/if}
</section>

{#if purgeModalOpen}
  <div
    class="modal-backdrop"
    role="presentation"
    onclick={() => {
      if (!purging) purgeModalOpen = false;
    }}
  >
    <div
      class="modal"
      role="dialog"
      aria-modal="true"
      aria-labelledby="purge-modal-title"
      tabindex="-1"
      onclick={(e) => e.stopPropagation()}
      onkeydown={(e) => {
        if (e.key === "Escape" && !purging) {
          purgeModalOpen = false;
        }
      }}
    >
      <h3 id="purge-modal-title">Liberar espaço real definitivamente?</h3>
      <p>
        Você está prestes a apagar permanentemente <strong>{entries.length} item(ns)</strong>
        (<span class="mono">{formatBinaryBytes(retainedBytes)}</span> alocados) da quarentena do heap-sweeper.
      </p>
      <div class="callout warn">
        Esta ação remove permanentemente apenas os itens dentro da quarentena do <strong>heap-sweeper</strong> — sua Lixeira do macOS não é tocada. O espaço real liberado depende de clones, hard links e snapshots do APFS.
      </div>
      <div class="modal-actions">
        <button
          type="button"
          class="btn"
          disabled={purging}
          onclick={() => (purgeModalOpen = false)}
        >
          Cancelar
        </button>
        <button
          type="button"
          class="btn btn-danger"
          disabled={purging}
          onclick={confirmPurge}
        >
          {purging ? "Apagando…" : "Apagar definitivamente"}
        </button>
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
    background: var(--surface);
  }

  .q-error {
    padding: 10px 16px;
    border-bottom: 1px solid var(--border);
    background: var(--surface-subtle);
    flex-shrink: 0;
  }

  .q-error-inner {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  .q-banner {
    padding: 12px 16px;
    background: var(--warn-bg);
    border-bottom: 1px solid var(--warn-border);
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
    font-size: 13px;
    color: var(--text-primary);
  }

  .q-banner-sub {
    margin-top: 2px;
    font-size: 12px;
    color: var(--text-secondary);
  }

  .q-empty {
    padding: 56px 24px;
    text-align: center;
    color: var(--text-secondary);
    max-width: 480px;
    margin: 0 auto;
  }

  .q-empty-title {
    margin: 0 0 6px;
    font-weight: 600;
    color: var(--text-primary);
  }

  .q-empty-sub {
    margin: 0;
    font-size: 12.5px;
  }

  .q-rows {
    flex: 1;
    overflow-y: auto;
    min-height: 0;
  }

  .q-row {
    display: grid;
    grid-template-columns: 92px minmax(0, 1fr) 128px 112px;
    gap: 12px;
    align-items: center;
    padding: 10px 16px;
    border-bottom: 1px solid var(--border);
  }

  .q-size {
    font-weight: 600;
    font-size: 12px;
    text-align: right;
    color: var(--text-primary);
  }

  .q-main {
    min-width: 0;
  }

  .q-path {
    font-family: var(--font-mono);
    font-size: 12px;
    color: var(--text-primary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .q-sub {
    font-size: 11.5px;
    color: var(--text-secondary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    margin-top: 1px;
  }

  .q-status {
    display: flex;
    justify-content: flex-end;
  }

  .q-actions {
    display: flex;
    justify-content: flex-end;
    gap: 6px;
  }

  .modal-backdrop {
    position: fixed;
    inset: 0;
    background: rgba(0, 0, 0, 0.36);
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 20px;
    z-index: 30;
  }

  .modal {
    width: 100%;
    max-width: 450px;
    background: var(--surface);
    border: 1px solid var(--border-strong);
    border-radius: 10px;
    padding: 18px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .modal h3 {
    margin: 0;
    font-size: 15px;
    font-weight: 600;
    color: var(--text-primary);
  }

  .modal p {
    margin: 0;
    font-size: 12.5px;
    color: var(--text-secondary);
    line-height: 1.5;
  }

  .modal p strong {
    color: var(--text-primary);
  }

  .modal-actions {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 4px;
  }
</style>
