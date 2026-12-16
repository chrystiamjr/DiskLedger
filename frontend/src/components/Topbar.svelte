<script lang="ts">
  import { formatBinaryBytes, formatVolumeUsedPercent } from "../lib/format";
  import type { ActiveTab, ThemeMode, VolumeInfo } from "../lib/types";

  interface Props {
    activeTab: ActiveTab;
    volumeInfo: VolumeInfo | null;
    quarantineCount: number;
    quarantineBytes: number;
    isScanning: boolean;
    hasScanned: boolean;
    resolvedTheme: ThemeMode;
    onSelectTab: (tab: ActiveTab) => void;
    onRescan: () => void;
    onCancel: () => void;
    onToggleTheme: () => void;
  }

  let {
    activeTab,
    volumeInfo,
    quarantineCount,
    quarantineBytes,
    isScanning,
    hasScanned,
    resolvedTheme,
    onSelectTab,
    onRescan,
    onCancel,
    onToggleTheme
  }: Props = $props();

  let usedPercent = $derived(
    volumeInfo ? formatVolumeUsedPercent(volumeInfo.usedBytes, volumeInfo.totalBytes) : 0
  );

  let volumeTooltip = $derived(
    volumeInfo
      ? `Volume principal: ${formatBinaryBytes(volumeInfo.usedBytes)} usados de ${formatBinaryBytes(volumeInfo.totalBytes)} (${formatBinaryBytes(volumeInfo.availableBytes)} livres)`
      : "Capacidade do volume principal"
  );

  let quarantinePillText = $derived(
    quarantineCount > 0
      ? `${quarantineCount} · ${formatBinaryBytes(quarantineBytes)}`
      : "0"
  );
</script>

<header class="topbar">
  <div class="topbar-left">
    <span class="app-title">DiskLedger</span>
    <div class="segmented" role="tablist" aria-label="Modos de visualização">
      <button
        type="button"
        role="tab"
        aria-selected={activeTab === "overview"}
        class="seg-btn"
        class:active={activeTab === "overview"}
        onclick={() => onSelectTab("overview")}
      >
        Visão Geral
      </button>
      <button
        type="button"
        role="tab"
        aria-selected={activeTab === "dumps"}
        class="seg-btn"
        class:active={activeTab === "dumps"}
        onclick={() => onSelectTab("dumps")}
      >
        Dumps .hprof
      </button>
      <button
        type="button"
        role="tab"
        aria-selected={activeTab === "quarantine"}
        class="seg-btn"
        class:active={activeTab === "quarantine"}
        onclick={() => onSelectTab("quarantine")}
      >
        Quarentena
        <span class="count-pill" class:has-items={quarantineCount > 0}>
          {quarantinePillText}
        </span>
      </button>
      <button
        type="button"
        role="tab"
        aria-selected={activeTab === "settings"}
        class="seg-btn"
        class:active={activeTab === "settings"}
        onclick={() => onSelectTab("settings")}
      >
        Configurações
      </button>
    </div>
  </div>

  <div class="topbar-right">
    <div class="volume-meter" title={volumeTooltip}>
      <div class="volume-track" aria-hidden="true">
        <div class="volume-fill" style:width={`${usedPercent}%`}></div>
      </div>
      <span class="volume-text">
        <span class="mono">{formatBinaryBytes(volumeInfo?.availableBytes)}</span> livres
      </span>
    </div>

    <button
      type="button"
      class="btn btn-subtle"
      onclick={onToggleTheme}
      title={resolvedTheme === "dark" ? "Mudar para aparência clara" : "Mudar para aparência escura"}
      aria-label={resolvedTheme === "dark" ? "Mudar para aparência clara" : "Mudar para aparência escura"}
    >
      {resolvedTheme === "dark" ? "Claro" : "Escuro"}
    </button>

    {#if isScanning}
      <button type="button" class="btn" onclick={onCancel}>Parar</button>
    {:else if hasScanned && activeTab !== "settings"}
      <button type="button" class="btn" onclick={onRescan}>Nova varredura</button>
    {/if}
  </div>
</header>

<style>
  .topbar {
    height: 52px;
    padding: 0 16px;
    background: var(--surface-subtle);
    border-bottom: 1px solid var(--border);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    flex-shrink: 0;
  }

  .topbar-left {
    display: flex;
    align-items: center;
    gap: 14px;
    min-width: 0;
  }

  .app-title {
    font-weight: 600;
    font-size: 13px;
    letter-spacing: -0.01em;
    color: var(--text-primary);
    flex-shrink: 0;
  }

  .segmented {
    display: inline-flex;
    background: var(--canvas);
    border: 1px solid var(--border);
    border-radius: 7px;
    padding: 2px;
    gap: 2px;
  }

  .seg-btn {
    border: 0;
    background: transparent;
    color: var(--text-secondary);
    font-family: var(--font-ui);
    font-size: 12px;
    font-weight: 500;
    padding: 4px 11px;
    border-radius: 5px;
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    white-space: nowrap;
  }

  .seg-btn:hover:not(.active) {
    color: var(--text-primary);
  }

  .seg-btn.active {
    background: var(--surface);
    color: var(--text-primary);
    border: 1px solid var(--border);
    padding: 3px 10px;
  }

  .count-pill {
    font-family: var(--font-mono);
    font-variant-numeric: tabular-nums;
    font-size: 11px;
    padding: 0 6px;
    border-radius: 99px;
    background: var(--surface-subtle);
    color: var(--text-secondary);
    border: 1px solid var(--border);
  }

  .count-pill.has-items {
    background: var(--warn-bg);
    color: var(--warn);
    border-color: var(--warn-border);
  }

  .topbar-right {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-shrink: 0;
  }

  .volume-meter {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 12px;
    color: var(--text-secondary);
  }

  .volume-track {
    width: 84px;
    height: 6px;
    border-radius: 3px;
    background: var(--border);
    overflow: hidden;
  }

  .volume-fill {
    height: 100%;
    background: var(--accent);
  }

  .volume-text {
    white-space: nowrap;
  }
</style>
