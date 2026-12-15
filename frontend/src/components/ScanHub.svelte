<script lang="ts">
  import { formatBinaryBytes, formatElapsed, shortenHomePath } from "../lib/format";
  import type { ProgressEvent, Settings, VolumeInfo } from "../lib/types";

  interface Props {
    mode: "idle" | "scanning";
    volumeInfo: VolumeInfo | null;
    settings: Settings | null;
    homeDir: string;
    progress: ProgressEvent | null;
    overviewCount: number;
    dumpsCount: number;
    onStartScan: () => void;
    onStopScan: () => void;
    onOpenSettings: () => void;
  }

  let {
    mode,
    volumeInfo,
    settings,
    homeDir,
    progress,
    overviewCount,
    dumpsCount,
    onStartScan,
    onStopScan,
    onOpenSettings
  }: Props = $props();

  const RADIUS = 88;
  const CIRCUMFERENCE = 2 * Math.PI * RADIUS;
  const TICKS = Array.from({ length: 36 }, (_, idx) => idx * 10);

  let percent = $derived.by(() => {
    if (mode === "idle") return 0;
    const raw = progress?.percent ?? 0;
    if (raw > 0) return Math.min(99, Math.max(2, Math.round(raw)));
    if (progress && progress.total > 0) {
      return Math.min(99, Math.max(2, Math.round((progress.completed / progress.total) * 100)));
    }
    return 4;
  });

  let isIndeterminate = $derived(mode === "scanning" && (!progress || (progress.percent ?? 0) <= 2));

  let dashOffset = $derived(CIRCUMFERENCE * (1 - percent / 100));

  let phaseHeading = $derived.by(() => {
    if (mode === "idle") return "Pronto para analisar o espaço em disco";
    if (progress?.phase === "dumps") return "Buscando dumps JVM (.hprof)…";
    if (progress && progress.total > 0) {
      return `Verificando áreas de armazenamento (${progress.completed}/${progress.total})`;
    }
    return "Iniciando varredura somente leitura…";
  });

  let activeGroupsSummary = $derived.by(() => {
    if (!settings) return "Configuração padrão · 30s · arquivo grande ≥ 100 MiB";
    const p = settings.presets;
    const enabledCount = [
      p.docker,
      p.simulators,
      p.applications,
      p.buildCaches,
      p.userCaches,
      p.personalFolders
    ].filter(Boolean).length;
    const extras = settings.customRoots.length;
    const parts: string[] = [];
    parts.push(`${enabledCount} grupo(s)${extras > 0 ? ` + ${extras} pasta(s)` : ""}`);
    if (p.hprofDumps) parts.push("Dumps .hprof");
    parts.push(`${settings.budgetSeconds}s`);
    parts.push(`prof. ${settings.overviewDepth}`);
    parts.push(`grande ≥ ${settings.largeFileMiB} MiB`);
    return parts.join(" · ");
  });

  let livePath = $derived(
    progress?.currentPath
      ? shortenHomePath(progress.currentPath, homeDir)
      : progress?.phase === "dumps"
        ? "Percorrendo pastas configuradas para .hprof…"
        : "Preparando medição de áreas…"
  );
</script>

<section class="hub">
  <div class="hub-header">
    <h1 class="hub-title" aria-live="polite">{phaseHeading}</h1>
    {#if mode === "idle"}
      <p class="hub-subtitle">
        A varredura é somente leitura. Nenhum arquivo é alterado até você escolher mover para a
        quarentena reversível.
      </p>
    {:else}
      <p class="hub-subtitle">
        Coletando áreas e dumps configurados; os resultados abrem assim que a busca concluir ou se
        você parar.
      </p>
    {/if}
  </div>

  <div class="ring-container" class:scanning={mode === "scanning"} class:indeterminate={isIndeterminate}>
    <svg class="ring-svg" width="208" height="208" viewBox="0 0 208 208" aria-hidden="true">
      <g class="dial-ticks">
        {#each TICKS as deg (deg)}
          <line
            x1="104"
            y1="6"
            x2="104"
            y2={deg % 30 === 0 ? "13" : "10"}
            transform={`rotate(${deg} 104 104)`}
          />
        {/each}
      </g>
      <circle class="ring-track" cx="104" cy="104" r={RADIUS} />
      {#if mode === "idle"}
        <circle class="ring-idle" cx="104" cy="104" r={RADIUS} />
      {:else}
        <circle
          class="ring-arc"
          cx="104"
          cy="104"
          r={RADIUS}
          stroke-dasharray={CIRCUMFERENCE}
          stroke-dashoffset={dashOffset}
        />
      {/if}
    </svg>

    {#if mode === "idle"}
      <button type="button" class="ring-center-btn" onclick={onStartScan}>
        <span class="ring-main-label">Iniciar Varredura</span>
        <span class="ring-sub-label">Somente leitura</span>
      </button>
    {:else}
      <button type="button" class="ring-center-btn scanning-btn" onclick={onStopScan}>
        <span class="ring-percent mono">{percent}%</span>
        <span class="ring-stop-label">Parar</span>
      </button>
    {/if}
  </div>

  {#if mode === "idle"}
    {#if volumeInfo}
      <div class="volume-summary">
        <span class="mono strong">{formatBinaryBytes(volumeInfo.availableBytes)}</span> livres de
        <span class="mono">{formatBinaryBytes(volumeInfo.totalBytes)}</span> no volume principal
      </div>
    {/if}

    <div class="scope-strip">
      <span>{activeGroupsSummary}</span>
      <button type="button" class="btn btn-subtle" onclick={onOpenSettings}>
        Configurar
      </button>
    </div>
  {:else}
    <div class="live-path mono" title={progress?.currentPath || ""}>
      {livePath}
    </div>

    <div class="live-stats">
      <span>Áreas medidas: <strong class="mono">{overviewCount}</strong></span>
      {#if settings?.presets.hprofDumps !== false}
        <span>Dumps .hprof: <strong class="mono">{dumpsCount}</strong></span>
      {/if}
      {#if progress && progress.elapsedMs > 0}
        <span>Tempo: <strong class="mono">{formatElapsed(progress.elapsedMs)}</strong></span>
      {/if}
    </div>
  {/if}
</section>

<style>
  .hub {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    padding: 32px 24px;
    gap: 22px;
    text-align: center;
    background: var(--canvas);
    min-height: 0;
  }

  .hub-header {
    display: flex;
    flex-direction: column;
    gap: 6px;
    max-width: 520px;
  }

  .hub-title {
    margin: 0;
    font-size: 18px;
    font-weight: 600;
    letter-spacing: -0.015em;
    color: var(--text-primary);
  }

  .hub-subtitle {
    margin: 0;
    font-size: 12.5px;
    color: var(--text-secondary);
  }

  .ring-container {
    position: relative;
    width: 208px;
    height: 208px;
    display: grid;
    place-items: center;
  }

  .ring-svg {
    position: absolute;
    inset: 0;
    transform: rotate(-90deg);
  }

  .dial-ticks line {
    stroke: var(--border-strong);
    stroke-width: 1;
    opacity: 0.45;
  }

  .ring-track {
    fill: none;
    stroke: var(--border);
    stroke-width: 7;
  }

  .ring-idle {
    fill: none;
    stroke: var(--accent);
    stroke-width: 7;
    opacity: 0.4;
    transition: opacity 0.15s ease;
  }

  .ring-container:hover .ring-idle {
    opacity: 0.68;
  }

  .ring-arc {
    fill: none;
    stroke: var(--accent);
    stroke-width: 7;
    stroke-linecap: round;
    transition: stroke-dashoffset 0.25s ease;
  }

  .ring-container.indeterminate .ring-svg {
    animation: spin-slow 2.2s linear infinite;
  }

  @keyframes spin-slow {
    from {
      transform: rotate(-90deg);
    }
    to {
      transform: rotate(270deg);
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .ring-container.indeterminate .ring-svg {
      animation: none;
    }
    .ring-arc {
      transition: none;
    }
  }

  .ring-center-btn {
    position: relative;
    z-index: 1;
    width: 152px;
    height: 152px;
    border-radius: 50%;
    border: 1px solid var(--border-strong);
    background: var(--surface);
    color: var(--text-primary);
    font: inherit;
    cursor: pointer;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 4px;
    transition: border-color 0.15s ease, background-color 0.15s ease;
  }

  .ring-center-btn:hover {
    border-color: var(--accent);
    background: var(--row-hover);
  }

  .ring-main-label {
    font-size: 14.5px;
    font-weight: 600;
    letter-spacing: -0.01em;
  }

  .ring-sub-label {
    font-size: 11.5px;
    color: var(--text-secondary);
  }

  .ring-percent {
    font-size: 26px;
    font-weight: 600;
    letter-spacing: -0.02em;
    color: var(--text-primary);
  }

  .ring-stop-label {
    font-size: 12px;
    font-weight: 500;
    color: var(--text-secondary);
    padding: 2px 10px;
    border-radius: 99px;
    border: 1px solid var(--border-strong);
    background: var(--canvas);
  }

  .scanning-btn:hover .ring-stop-label {
    border-color: var(--danger);
    color: var(--danger);
  }

  .volume-summary {
    font-size: 12.5px;
    color: var(--text-secondary);
  }

  .volume-summary .strong {
    color: var(--text-primary);
    font-weight: 600;
  }

  .scope-strip {
    display: inline-flex;
    align-items: center;
    gap: 10px;
    padding: 7px 12px;
    border-radius: 8px;
    background: var(--surface);
    border: 1px solid var(--border);
    font-size: 12px;
    color: var(--text-secondary);
    flex-wrap: wrap;
    justify-content: center;
  }

  .live-path {
    max-width: 560px;
    width: 100%;
    padding: 8px 12px;
    border-radius: 6px;
    background: var(--surface);
    border: 1px solid var(--border);
    font-size: 12px;
    color: var(--text-secondary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .live-stats {
    display: flex;
    align-items: center;
    gap: 18px;
    font-size: 12px;
    color: var(--text-secondary);
  }

  .live-stats strong {
    color: var(--text-primary);
    font-weight: 600;
  }
</style>
