<script lang="ts">
  import { formatBinaryBytes, formatElapsed } from "../lib/format";
  import { shortenHomePath } from "../lib/paths";
  import { translate, type MessageKey } from "../lib/i18n";
  import type { Locale, ProgressEvent, Settings, VolumeInfo } from "../lib/types";

  interface Props {
    locale: Locale;
    mode: "idle" | "scanning";
    volumeInfo: VolumeInfo | null;
    settings: Settings | null;
    homeDir: string;
    progress: ProgressEvent | null;
    overviewCount: number;
    dumpsCount: number;
    snapshotCount: number;
    snapshotsOpen: boolean;
    onStartScan: () => void;
    onStopScan: () => void;
    onOpenSettings: () => void;
    onToggleSnapshots: () => void;
  }

  let {
    locale,
    mode,
    volumeInfo,
    settings,
    homeDir,
    progress,
    overviewCount,
    dumpsCount,
    snapshotCount,
    snapshotsOpen,
    onStartScan,
    onStopScan,
    onOpenSettings,
    onToggleSnapshots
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

  const t = (key: MessageKey, params?: Record<string, string | number>) =>
    translate(locale, key, params);

  let phaseHeading = $derived.by(() => {
    if (mode === "idle") return t("hub.titleIdle");
    if (progress?.phase === "dumps") return t("hub.titleDumps");
    if (progress && progress.total > 0) {
      return t("hub.titleMeasuring", {
        completed: progress.completed,
        total: progress.total
      });
    }
    return t("hub.titleStarting");
  });

  let activeGroupsSummary = $derived.by(() => {
    if (!settings) return t("hub.defaultSummary");
    const p = settings.presets;
    const enabledCount = [
      p.docker,
      p.simulators,
      p.aiModels,
      p.packageStores,
      p.agentWorktrees,
      p.applications,
      p.buildCaches,
      p.userCaches,
      p.personalFolders
    ].filter(Boolean).length;
    const extrasCount = settings.customRoots.length;
    const extras = extrasCount > 0 ? t("hub.groupsExtras", { count: extrasCount }) : "";
    const parts: string[] = [];
    parts.push(t("hub.groupsSummary", { count: enabledCount, extras }));
    if (p.hprofDumps) parts.push(t("hub.dumpsSummary"));
    parts.push(`${settings.budgetSeconds}s`);
    parts.push(t("hub.depthShort", { depth: settings.overviewDepth }));
    parts.push(t("hub.largeShort", { mib: settings.largeFileMiB }));
    return parts.join(" · ");
  });

  let livePath = $derived(
    progress?.currentPath
      ? shortenHomePath(progress.currentPath, homeDir)
      : progress?.phase === "dumps"
        ? t("hub.liveScanningDumps")
        : t("hub.livePreparing")
  );
</script>

<section class="hub">
  <div class="hub-header">
    <h1 class="hub-title" aria-live="polite">{phaseHeading}</h1>
    {#if mode === "idle"}
      <p class="hub-subtitle">{t("hub.subtitleIdle")}</p>
    {:else}
      <p class="hub-subtitle">{t("hub.subtitleScanning")}</p>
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
        <span class="ring-main-label">{t("hub.startScan")}</span>
        <span class="ring-sub-label">{t("hub.readOnly")}</span>
      </button>
    {:else}
      <button type="button" class="ring-center-btn scanning-btn" onclick={onStopScan}>
        <span class="ring-percent mono">{percent}%</span>
        <span class="ring-stop-label">{t("hub.stop")}</span>
      </button>
    {/if}
  </div>

  {#if mode === "idle"}
    {#if volumeInfo}
      <div class="volume-summary">
        {t("hub.volumeLine", {
          available: formatBinaryBytes(volumeInfo.availableBytes, locale),
          total: formatBinaryBytes(volumeInfo.totalBytes, locale)
        })}
      </div>
    {/if}

    <div class="scope-strip">
      <span>{activeGroupsSummary}</span>
      <button type="button" class="btn btn-subtle" onclick={onOpenSettings}>
        {t("hub.configure")}
      </button>
    </div>

    {#if snapshotCount > 0}
      <button
        type="button"
        class="snapshot-pill"
        class:active={snapshotsOpen}
        aria-expanded={snapshotsOpen}
        aria-label={t("snapshots.pillAria", { count: snapshotCount })}
        onclick={onToggleSnapshots}
      >
        {t("snapshots.pillLabel", { count: snapshotCount })}
      </button>
    {/if}
  {:else}
    <div class="live-path mono" title={progress?.currentPath || ""}>
      {livePath}
    </div>

    <div class="live-stats">
      <span>{t("hub.areasMeasured")} <strong class="mono">{overviewCount}</strong></span>
      {#if settings?.presets.hprofDumps !== false}
        <span>{t("hub.dumpsFound")} <strong class="mono">{dumpsCount}</strong></span>
      {/if}
      {#if progress && progress.elapsedMs > 0}
        <span>{t("hub.elapsed")} <strong class="mono">{formatElapsed(progress.elapsedMs, locale)}</strong></span>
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
    justify-content: flex-start;
    padding: 32px 24px;
    gap: 22px;
    text-align: center;
    background: var(--canvas);
    min-height: 0;
    overflow-y: auto;
  }

  .hub > :first-child {
    margin-top: auto;
  }

  .hub > :last-child {
    margin-bottom: auto;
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

  .snapshot-pill {
    display: inline-flex;
    align-items: center;
    padding: 3px 11px;
    border-radius: 99px;
    border: 1px solid var(--warn-border);
    background: var(--warn-bg);
    color: var(--warn);
    font-family: var(--font-ui);
    font-size: 11.5px;
    font-weight: 500;
    cursor: pointer;
    white-space: nowrap;
  }

  .snapshot-pill:hover {
    filter: brightness(0.97);
  }

  .snapshot-pill.active {
    box-shadow: inset 0 0 0 1px currentColor;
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
