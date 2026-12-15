<script lang="ts">
  import {
    breadcrumbLabel,
    filterByMinDisplayMiB,
    formatAgeDays,
    formatBinaryBytes,
    formatElapsed,
    formatStatusShort,
    isCriticalProtected,
    pruneOverlappingPaths,
    shortenHomePath,
    splitObservations
  } from "../lib/format";
  import type { Observation, ProgressEvent } from "../lib/types";

  interface Props {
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
    onSelect: (obs: Observation) => void;
    onToggleCheck: (path: string, checked: boolean) => void;
    onClearChecks: () => void;
    onDrill: (path: string) => void;
    onNavigateBreadcrumb: (index: number | null) => void;
    onRetry: (path: string, budgetSeconds: number) => void;
    onBulkStage: (paths: string[]) => void;
    onToggleLargeFiles: (enabled: boolean) => void;
    onChangeMinFileMiB: (mib: number) => void;
  }

  let {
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
    onSelect,
    onToggleCheck,
    onClearChecks,
    onDrill,
    onNavigateBreadcrumb,
    onRetry,
    onBulkStage,
    onToggleLargeFiles,
    onChangeMinFileMiB
  }: Props = $props();

  let showAllBelowMin = $state(false);
  let showLegend = $state(false);
  let legendAnchorEl = $state<HTMLDivElement | null>(null);

  function handleWindowClick(event: MouseEvent) {
    if (!showLegend) return;
    if (legendAnchorEl && event.target instanceof Node && legendAnchorEl.contains(event.target)) {
      return;
    }
    showLegend = false;
  }

  function handleWindowKeydown(event: KeyboardEvent) {
    if (showLegend && event.key === "Escape") {
      showLegend = false;
    }
  }
  let grouped = $derived(splitObservations(observations));
  let filteredMeasured = $derived(
    showAllBelowMin
      ? { visible: grouped.measured, hiddenCount: 0 }
      : filterByMinDisplayMiB(grouped.measured, minDisplayMiB)
  );
  let measured = $derived(filteredMeasured.visible);
  let hiddenSmallCount = $derived(filteredMeasured.hiddenCount);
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
    if (mode === "dumps" || obs.category === "possible_dump") {
      const age = formatAgeDays(obs.modTimeUnix);
      if (age) parts.push(age);
    }
    if (obs.status === "partial") {
      parts.push("medição parcial");
    } else if (obs.status === "duplicate_hardlink") {
      parts.push("hard link duplicado");
    } else if (obs.status === "skipped_symlink") {
      parts.push("symlink ignorado");
    } else if (obs.status === "skipped_mount") {
      parts.push("outro volume ignorado");
    }
    if (obs.hint) {
      parts.push(obs.hint);
    }
    return parts.join(" · ");
  }

  function attentionSubtext(obs: Observation): string {
    if (obs.status === "permission_denied") {
      return "Sem permissão (TCC) — conceda Acesso Total ao Disco em Ajustes do Sistema > Privacidade e Segurança para medir esta área.";
    }
    if (obs.status === "timeout") {
      return "Tempo limite atingido — retome isoladamente com orçamento de 120s.";
    }
    return obs.detail || obs.hint || "Área incompleta durante a varredura.";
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
        <strong>Dumps JVM (.hprof)</strong>
      {:else if drillStack.length === 0}
        <strong>Visão Geral do Mac</strong>
      {:else}
        <button type="button" class="crumb-link" onclick={() => onNavigateBreadcrumb(null)}>
          Visão Geral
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
          <span>Arquivos grandes (&gt;=</span>
          <input
            class="mib-input mono"
            type="number"
            min="1"
            max="102400"
            step="10"
            value={minFileMiB}
            onchange={handleMiBChange}
            aria-label="Tamanho mínimo em MiB para arquivos grandes"
          />
          <span>MiB)</span>
        </label>
      {/if}

      <span class="meta-text">
        {#if isScanning}
          {#if retryingPath}
            Retomando <span class="mono">{shortenHomePath(retryingPath, homeDir)}</span> (120s)…
          {:else if progress && progress.total > 0}
            Medindo <span class="mono">{progress.completed}/{progress.total}</span>
            {#if progress.elapsedMs > 0}
              · <span class="mono">{formatElapsed(progress.elapsedMs)}</span>
            {/if}
          {:else if progress && progress.elapsedMs > 0}
            Escaneando… <span class="mono">{formatElapsed(progress.elapsedMs)}</span>
          {:else}
            Escaneando…
          {/if}
        {:else if mode === "dumps"}
          {measured.length} arquivo(s) encontrado(s)
        {:else if drillStack.length > 0}
          Profundidade 1 · {measured.length} item(ns)
        {:else}
          {measured.length}/{measured.length + attention.length} áreas concluídas · espaço ocupado não soma nem garante recuperação
        {/if}
        {#if hiddenSmallCount > 0}
          · <button type="button" class="crumb-link" onclick={() => (showAllBelowMin = true)}>+{hiddenSmallCount} &lt; {minDisplayMiB} MiB</button>
        {:else if showAllBelowMin && minDisplayMiB > 0}
          · <button type="button" class="crumb-link" onclick={() => (showAllBelowMin = false)}>ocultar &lt; {minDisplayMiB} MiB</button>
        {/if}
      </span>

      <div class="legend-anchor" bind:this={legendAnchorEl}>
        <button
          type="button"
          class="legend-btn"
          aria-expanded={showLegend}
          aria-haspopup="dialog"
          aria-label="Entender cores das barras e tags de risco"
          title="Entender cores das barras e tags de risco"
          onclick={() => (showLegend = !showLegend)}
        >
          <span class="legend-icon" aria-hidden="true">?</span>
          <span>Cores</span>
        </button>

        {#if showLegend}
          <div class="legend-popover" role="dialog" aria-label="Significado das cores e tags">
            <div class="legend-title">O que cada cor indica</div>
            <div class="legend-item">
              <span class="legend-swatch blue" aria-hidden="true"></span>
              <div>
                <strong>Azul · Quarentena reversível</strong>
                <p>Caches técnicos, dumps .hprof ou arquivos elegíveis. Podem ir para a Quarentena com restauração.</p>
              </div>
            </div>
            <div class="legend-item">
              <span class="legend-swatch red" aria-hidden="true"></span>
              <div>
                <strong>Vermelho · Crítico (não apagar)</strong>
                <p>Discos virtuais (ex.: Docker.raw), sistema, .git e backups. Apagar manualmente pode destruir dados ou quebrar apps.</p>
              </div>
            </div>
            <div class="legend-item">
              <span class="legend-swatch gray" aria-hidden="true"></span>
              <div>
                <strong>Cinza · Protegido / Guiado</strong>
                <p>Apps, simuladores e pastas pessoais. Somente leitura aqui ou limpeza guiada na ferramenta externa.</p>
              </div>
            </div>
          </div>
        {/if}
      </div>
    </div>
  </div>

  <div class="list-header" aria-hidden="true">
    <span></span>
    <span class="align-right">Alocado</span>
    <span>Área / Caminho</span>
    <span class="align-right">Ação</span>
  </div>

  <div class="rows" role="listbox" aria-label="Áreas de armazenamento">
    {#if observations.length === 0}
      <div class="empty-state">
        {#if isScanning}
          <p class="empty-title">
            {mode === "dumps" ? "Procurando arquivos .hprof…" : "Medindo áreas de armazenamento…"}
          </p>
          <p class="empty-sub">
            Os resultados aparecem em tempo real conforme cada medição termina.
          </p>
        {:else if mode === "dumps"}
          <p class="empty-title">Nenhum dump .hprof encontrado.</p>
          <p class="empty-sub">
            Nenhum arquivo corresponde às pastas e filtros definidos em Configurações.
          </p>
        {:else if drillStack.length > 0}
          <p class="empty-title">Pasta sem itens listáveis.</p>
          <p class="empty-sub">
            Ative “Arquivos grandes” acima ou volte para a Visão Geral.
          </p>
        {:else}
          <p class="empty-title">Nenhuma área medida ainda.</p>
          <p class="empty-sub">Clique em Nova varredura na barra superior para iniciar o diagnóstico.</p>
        {/if}
      </div>
    {:else if measured.length === 0 && attention.length === 0 && hiddenSmallCount > 0}
      <div class="empty-state">
        <p class="empty-title">
          Todos os {hiddenSmallCount} item(ns) estão abaixo de {minDisplayMiB} MiB.
        </p>
        <p class="empty-sub">
          Ajuste o limite mínimo em Configurações ou exiba temporariamente todos os itens.
        </p>
        <button
          type="button"
          class="btn"
          style="margin-top: 8px"
          onclick={() => (showAllBelowMin = true)}
        >
          Mostrar todos ({hiddenSmallCount})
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
                aria-label={`Selecionar ${displayLabel(obs)}`}
                onclick={(e) => e.stopPropagation()}
                onchange={(e) => onToggleCheck(obs.path, e.currentTarget.checked)}
              />
            {/if}
          </div>

          <div class="row-size">{formatBinaryBytes(obs.allocatedBytes)}</div>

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
                <span class="tag danger" title="Área crítica — clique na linha para ver o motivo">Crítico</span>
              {/if}
              <button
                type="button"
                class="btn btn-subtle"
                onclick={(e) => {
                  e.stopPropagation();
                  onDrill(obs.path);
                }}
              >
                Abrir
              </button>
            {:else if critical}
              <span class="tag danger" title="Não apagar manualmente — clique para ver o motivo">Não apagar</span>
            {:else if obs.actionMode === "quarantine" && obs.eligible}
              <span class="tag safe">Reversível</span>
            {:else if obs.actionMode === "guided"}
              <span class="tag">Guiado</span>
            {:else}
              <span class="tag">Somente leitura</span>
            {/if}
          </div>
        </div>
      {/each}

      {#if attention.length > 0}
        <div class="section-divider">
          <span>Incompletas ou bloqueadas ({attention.length}) — não contadas como vazias</span>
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

            <div class="row-size warn-text">{formatStatusShort(obs.status)}</div>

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
                  {isRetrying ? "Retomando…" : "Retomar (120s)"}
                </button>
              {:else if obs.status === "permission_denied"}
                <span class="tag warn">Acesso Total</span>
              {/if}
            </div>
          </div>
        {/each}
      {/if}
    {/if}
  </div>

  <div class="list-footer">
    {#if checkedSummary.count === 0}
      <span>Selecione itens elegíveis para mover à Quarentena reversível.</span>
      <span class="mono footer-note">APFS · somente leitura até agir</span>
    {:else}
      <span>
        <strong>{checkedSummary.count}</strong> selecionado(s) ·
        <span class="mono">{formatBinaryBytes(checkedSummary.bytes)}</span> alocados
      </span>
      <div class="footer-actions">
        <button type="button" class="btn btn-subtle" disabled={stagingBusy} onclick={onClearChecks}>
          Limpar
        </button>
        <button
          type="button"
          class="btn btn-primary"
          disabled={stagingBusy}
          onclick={() => onBulkStage(checkedSummary.paths)}
        >
          {stagingBusy ? "Movendo…" : "Mover para Quarentena"}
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
    grid-template-columns: 24px 92px minmax(0, 1fr) 144px;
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
    grid-template-columns: 24px 92px minmax(0, 1fr) 144px;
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
