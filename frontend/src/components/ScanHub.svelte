<script lang="ts">
  import { Button } from "../design-system";
  import { countEnabledScanPresets } from "../lib/areaList";
  import { formatBinaryBytes, formatElapsed, formatVolumeUsedPercent } from "../lib/format";
  import { shortenHomePath } from "../lib/paths";
  import { translate, type MessageKey } from "../lib/i18n";
  import type { Locale, ProgressEvent, Settings, VolumeInfo } from "../lib/types";

  interface Props {
    locale: Locale;
    mode: "idle" | "scanning";
    targetTab?: "overview" | "dumps";
    showVolume?: boolean;
    volumeInfo: VolumeInfo | null;
    settings: Settings | null;
    homeDir: string;
    progress: ProgressEvent | null;
    overviewCount: number;
    dumpsCount: number;
    snapshotCount: number;
    snapshotsOpen: boolean;
    onStartScan: () => void;
    onStartDumpsScan?: () => void;
    onStopScan: () => void;
    onOpenSettings: () => void;
    onToggleSnapshots: () => void;
  }

  let {
    locale,
    mode,
    targetTab = "overview",
    showVolume = false,
    volumeInfo,
    settings,
    homeDir,
    progress,
    overviewCount,
    dumpsCount,
    snapshotCount,
    snapshotsOpen,
    onStartScan,
    onStartDumpsScan,
    onStopScan,
    onOpenSettings,
    onToggleSnapshots
  }: Props = $props();

  const t = (key: MessageKey, params?: Record<string, string | number>) =>
    translate(locale, key, params);

  let percent = $derived.by(() => {
    if (mode === "idle") return 0;
    const raw = progress?.percent ?? 0;
    if (raw > 0) return Math.min(99, Math.max(2, Math.round(raw)));
    if (progress && progress.total > 0) {
      return Math.min(99, Math.max(2, Math.round((progress.completed / progress.total) * 100)));
    }
    return 6;
  });

  let volumeUsedPct = $derived(
    volumeInfo ? formatVolumeUsedPercent(volumeInfo.usedBytes, volumeInfo.totalBytes) : 0
  );

  let phaseHeading = $derived.by(() => {
    if (mode === "idle") {
      return targetTab === "dumps" ? t("hub.titleDumpsIdle") : t("hub.titleIdle");
    }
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
    if (targetTab === "dumps") {
      return t("hub.dumpsScopeSummary", {
        folders: settings?.dumpScanFolders.length ?? 0,
        minSize: settings?.dumpMinSizeMB ?? 0,
        minAge: settings?.dumpMinAgeDays ?? 7
      });
    }
    if (!settings) return t("hub.defaultSummary");
    const enabledCount = countEnabledScanPresets(settings.presets);
    const extrasCount = settings.customRoots.length;
    const extras = extrasCount > 0 ? t("hub.groupsExtras", { count: extrasCount }) : "";
    const parts: string[] = [];
    parts.push(t("hub.groupsSummary", { count: enabledCount, extras }));
    if (settings.presets.hprofDumps) parts.push(t("hub.dumpsSummary"));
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
  <div class="hub-card">
    <div class="hub-header">
      <h2 class="hub-title" aria-live="polite">{phaseHeading}</h2>
      <p class="hub-subtitle">
        {mode === "idle"
          ? targetTab === "dumps"
            ? t("hub.subtitleDumpsIdle")
            : t("hub.subtitleIdle")
          : t("hub.subtitleScanning")}
      </p>
    </div>

    {#if mode === "idle"}
      {#if volumeInfo && showVolume}
        <div class="volume-panel">
          <div class="volume-row">
            <span class="volume-summary">
              {t("hub.volumeLine", {
                available: formatBinaryBytes(volumeInfo.availableBytes, locale),
                total: formatBinaryBytes(volumeInfo.totalBytes, locale)
              })}
            </span>
            <span class="volume-pct mono">{volumeUsedPct}%</span>
          </div>
          <div class="volume-track" aria-hidden="true">
            <div
              class="volume-fill"
              class:is-warn={volumeUsedPct >= 75 && volumeUsedPct < 90}
              class:is-danger={volumeUsedPct >= 90}
              style:width={`${volumeUsedPct}%`}
            ></div>
          </div>
        </div>
      {/if}

      <div class="hub-cta-row">
        <Button
          variant="primary"
          class="ring-center-btn"
          onclick={targetTab === "dumps" && onStartDumpsScan ? onStartDumpsScan : onStartScan}
        >
          {targetTab === "dumps" && onStartDumpsScan ? t("topbar.scanDumps") : t("hub.startScan")}
        </Button>
        <Button variant="secondary" onclick={onOpenSettings}>
          {t("hub.configure")}
        </Button>
      </div>

      <div class="scope-strip">
        <span>{activeGroupsSummary}</span>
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
      </div>
    {:else}
      <div class="scan-progress-panel">
        <div class="scan-progress-head">
          <span class="scan-progress-pct mono">{percent}%</span>
          <Button variant="secondary" onclick={onStopScan}>
            {t("hub.stop")}
          </Button>
        </div>
        <div class="progress-track" role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={percent}>
          <div class="progress-fill" style:width={`${percent}%`}></div>
        </div>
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
      </div>
    {/if}
  </div>
</section>

<style>
  .hub {
    flex: 1;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 32px 24px;
    background: var(--color-bg);
    min-height: 0;
    overflow-y: auto;
  }

  .hub-card {
    width: 100%;
    max-width: 540px;
    padding: 28px;
    border-radius: var(--radius-lg);
    background: var(--color-surface);
    border: 1px solid var(--color-border);
    display: flex;
    flex-direction: column;
    gap: 20px;
  }

  .hub-header {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .hub-title {
    margin: 0;
    font-size: var(--text-lg);
    font-weight: var(--font-weight-semibold);
    letter-spacing: var(--tracking-heading);
    color: var(--color-text);
  }

  .hub-subtitle {
    margin: 0;
    font-size: var(--text-sm);
    color: var(--color-text-secondary);
    line-height: var(--leading-normal);
  }

  .volume-panel {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding-top: 14px;
    border-top: 1px solid var(--color-border);
  }

  .volume-row {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 12px;
  }

  .volume-summary {
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
  }

  .volume-pct {
    font-size: var(--text-xs);
    font-weight: var(--font-weight-semibold);
    color: var(--color-text);
  }

  .volume-track,
  .progress-track {
    width: 100%;
    height: 6px;
    border-radius: 999px;
    background: var(--color-subtle);
    overflow: hidden;
  }

  .volume-fill,
  .progress-fill {
    height: 100%;
    border-radius: 999px;
    background: var(--color-primary-text);
    transition: width var(--motion-panel);
  }

  .volume-fill.is-warn {
    background: var(--color-warn);
  }

  .volume-fill.is-danger {
    background: var(--color-danger);
  }

  .hub-cta-row {
    display: flex;
    align-items: center;
    gap: 10px;
  }

  .hub-cta-row :global(.ring-center-btn) {
    padding: 0 16px;
  }

  .scope-strip {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    padding-top: 12px;
    border-top: 1px solid var(--color-border);
    font-size: var(--text-xs);
    color: var(--color-text-tertiary);
    flex-wrap: wrap;
  }

  .snapshot-pill {
    display: inline-flex;
    align-items: center;
    height: 26px;
    padding: 0 11px;
    border-radius: 999px;
    border: 1px solid var(--color-warn-border);
    background: var(--color-warn-soft);
    color: var(--color-warn);
    font-family: var(--font-ui);
    font-size: var(--text-xs);
    font-weight: var(--font-weight-medium);
    cursor: pointer;
    white-space: nowrap;
  }

  .snapshot-pill:hover {
    filter: brightness(0.97);
  }

  .snapshot-pill.active {
    box-shadow: inset 0 0 0 1px currentColor;
  }

  .scan-progress-panel {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }

  .scan-progress-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  .scan-progress-pct {
    font-size: var(--text-xl);
    font-weight: var(--font-weight-semibold);
    letter-spacing: var(--tracking-hero);
    color: var(--color-text);
  }

  .live-path {
    padding: 4px 0;
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .live-stats {
    display: flex;
    align-items: center;
    gap: 16px;
    flex-wrap: wrap;
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
  }

  .live-stats strong {
    color: var(--color-text);
    font-weight: var(--font-weight-semibold);
  }

  @media (prefers-reduced-motion: reduce) {
    .volume-fill,
    .progress-fill {
      transition: none;
    }
  }
</style>
