<script lang="ts">
  import type { Snippet } from "svelte";
  import VolumeMeter from "../molecules/VolumeMeter.svelte";

  export type SidebarNavIcon = "overview" | "dumps" | "quarantine" | "history" | "settings";

  export interface SidebarNavItem {
    id: string;
    label: string;
    icon: SidebarNavIcon;
    tooltip?: string;
    badge?: string | null;
    badgeWarn?: boolean;
  }

  interface Props {
    appTitle?: string;
    navAriaLabel: string;
    items: SidebarNavItem[];
    activeId: string;
    collapsed?: boolean;
    collapseAriaLabel?: string;
    volumeLabel?: string;
    volumeSummary?: string;
    volumePercent?: number | null;
    volumeTooltip?: string;
    onSelect: (id: string) => void;
    onToggleCollapse: () => void;
    bottomExtra?: Snippet;
    footerActions?: Snippet;
  }

  let {
    appTitle = "DiskLedger",
    navAriaLabel,
    items,
    activeId,
    collapsed = false,
    collapseAriaLabel = "Toggle sidebar",
    volumeLabel = "Startup Volume",
    volumeSummary = "—",
    volumePercent = null,
    volumeTooltip,
    onSelect,
    onToggleCollapse,
    bottomExtra,
    footerActions
  }: Props = $props();

  function formatBadge(raw: string | null | undefined): string | null {
    if (raw == null) return null;
    const numeric = Number.parseInt(raw, 10);
    if (Number.isFinite(numeric) && String(numeric) === raw && numeric > 999) {
      return "999+";
    }
    return raw;
  }
</script>

<nav class="ds-sidebar" class:is-collapsed={collapsed} aria-label={navAriaLabel}>
  <div class="ds-sidebar-inset" aria-hidden="true"></div>
  <div class="ds-sidebar-top">
    <div class="ds-sidebar-drag">
      {#if !collapsed}
        <span class="ds-sidebar-brand">{appTitle}</span>
      {/if}
      <button
        type="button"
        class="ds-collapse-btn"
        aria-expanded={!collapsed}
        aria-label={collapseAriaLabel}
        aria-keyshortcuts="Control+Meta+S"
        title={`${collapseAriaLabel} (⌃⌘S)`}
        onclick={onToggleCollapse}
      >
        <svg width="14" height="14" viewBox="0 0 14 14" fill="none" aria-hidden="true">
          <path
            d="M2.2 3.2C2.2 2.65 2.65 2.2 3.2 2.2H10.8C11.35 2.2 11.8 2.65 11.8 3.2V10.8C11.8 11.35 11.35 11.8 10.8 11.8H3.2C2.65 11.8 2.2 11.35 2.2 10.8V3.2ZM5.4 2.2V11.8"
            stroke="currentColor"
            stroke-width="1.2"
            stroke-linecap="round"
          />
        </svg>
      </button>
    </div>

    <ul class="ds-nav-list">
      {#each items as item (item.id)}
        {@const isActive = item.id === activeId}
        {@const badgeText = formatBadge(item.badge)}
        <li>
          <button
            type="button"
            data-nav-tab={item.id}
            aria-current={isActive ? "page" : undefined}
            title={item.tooltip || (collapsed ? item.label : undefined)}
            class="ds-nav-item"
            class:is-active={isActive}
            class:has-compact-badge={collapsed && badgeText != null && badgeText !== "0"}
            onclick={() => onSelect(item.id)}
          >
            <span class="ds-nav-lead">
              <span class="ds-nav-icon" aria-hidden="true">
                {#if item.icon === "overview"}
                  <svg width="15" height="15" viewBox="0 0 16 16" fill="none">
                    <rect x="2" y="3" width="12" height="10" rx="2" stroke="currentColor" stroke-width="1.35" />
                    <path d="M2 9.5H14M10.5 11.3H11.8" stroke="currentColor" stroke-width="1.35" stroke-linecap="round" />
                  </svg>
                {:else if item.icon === "dumps"}
                  <svg width="15" height="15" viewBox="0 0 16 16" fill="none">
                    <path
                      d="M4.2 2.2H9.5L12.6 5.3V12.8C12.6 13.35 12.15 13.8 11.6 13.8H4.2C3.65 13.8 3.2 13.35 3.2 12.8V3.2C3.2 2.65 3.65 2.2 4.2 2.2Z"
                      stroke="currentColor"
                      stroke-width="1.35"
                      stroke-linejoin="round"
                    />
                    <path d="M9.3 2.3V5.5H12.5" stroke="currentColor" stroke-width="1.35" stroke-linejoin="round" />
                  </svg>
                {:else if item.icon === "quarantine"}
                  <svg width="15" height="15" viewBox="0 0 16 16" fill="none">
                    <path
                      d="M2.5 5.2L8 2.2L13.5 5.2V10.8L8 13.8L2.5 10.8V5.2Z"
                      stroke="currentColor"
                      stroke-width="1.35"
                      stroke-linejoin="round"
                    />
                    <path d="M2.8 5.4L8 8.3L13.2 5.4M8 8.3V13.6" stroke="currentColor" stroke-width="1.35" stroke-linecap="round" />
                  </svg>
                {:else if item.icon === "history"}
                  <svg width="15" height="15" viewBox="0 0 16 16" fill="none">
                    <circle cx="8" cy="8" r="5.6" stroke="currentColor" stroke-width="1.35" />
                    <path d="M8 4.8V8.2L10.4 9.7" stroke="currentColor" stroke-width="1.35" stroke-linecap="round" stroke-linejoin="round" />
                  </svg>
                {:else}
                  <svg width="15" height="15" viewBox="0 0 16 16" fill="none">
                    <circle cx="8" cy="8" r="2.2" stroke="currentColor" stroke-width="1.35" />
                    <path
                      d="M8 2.2V3.6M8 12.4V13.8M2.2 8H3.6M12.4 8H13.8M3.9 3.9L4.9 4.9M11.1 11.1L12.1 12.1M12.1 3.9L11.1 4.9M4.9 11.1L3.9 12.1"
                      stroke="currentColor"
                      stroke-width="1.35"
                      stroke-linecap="round"
                    />
                  </svg>
                {/if}
              </span>
              <span class="ds-nav-label" class:sr-only={collapsed}>{item.label}</span>
            </span>

            {#if badgeText != null && badgeText !== "0"}
              <span
                class="ds-nav-badge mono"
                class:is-warn={item.badgeWarn}
                class:is-compact={collapsed}
              >
                {badgeText}
              </span>
            {/if}
          </button>
        </li>
      {/each}
    </ul>
  </div>

  <div class="ds-sidebar-bottom">
    {#if bottomExtra && !collapsed}
      <div class="ds-sidebar-extra">
        {@render bottomExtra()}
      </div>
    {/if}
    {#if !collapsed}
      <VolumeMeter
        label={volumeLabel}
        summary={volumeSummary}
        percent={volumePercent}
        tooltip={volumeTooltip}
      />
    {:else}
      <div
        class="ds-volume-mini"
        role="progressbar"
        aria-label={`${volumeLabel}: ${volumeSummary}`}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={volumePercent ?? 0}
        title={volumeTooltip || volumeSummary}
      >
        <span class="ds-volume-mini-pct mono">{volumePercent != null ? `${volumePercent}%` : "—"}</span>
        <span class="ds-volume-mini-track" aria-hidden="true">
          <span
            class="ds-volume-mini-fill"
            class:is-warn={volumePercent != null && volumePercent >= 75 && volumePercent < 90}
            class:is-danger={volumePercent != null && volumePercent >= 90}
            style:width={`${volumePercent ?? 0}%`}
          ></span>
        </span>
      </div>
    {/if}
    {#if footerActions}
      <div class="ds-sidebar-footer-actions" class:is-collapsed={collapsed}>
        {@render footerActions()}
      </div>
    {/if}
  </div>
</nav>

<style>
  .ds-sidebar {
    width: var(--container-sidebar);
    flex-shrink: 0;
    height: 100%;
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    padding: 0 10px 12px;
    background: color-mix(in srgb, var(--color-bg) calc(var(--opacity-glass) * 100%), transparent);
    backdrop-filter: blur(20px);
    -webkit-backdrop-filter: blur(20px);
    border-right: 1px solid var(--color-border);
    transition: width var(--motion-panel);
    overflow: hidden;
  }

  .ds-sidebar.is-collapsed {
    width: var(--container-sidebar-collapsed);
    padding: 0 8px 12px;
  }

  .ds-sidebar-inset {
    height: 38px;
    flex-shrink: 0;
    --wails-draggable: drag;
  }

  .ds-sidebar-top {
    display: flex;
    flex-direction: column;
    gap: 10px;
    min-height: 0;
    flex: 1;
  }

  .ds-sidebar-drag {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
    padding: 0 8px;
    height: 28px;
    --wails-draggable: drag;
  }

  .ds-sidebar.is-collapsed .ds-sidebar-drag {
    justify-content: center;
    padding: 0;
  }

  .ds-sidebar-brand {
    font-size: var(--text-xs);
    font-weight: var(--font-weight-semibold);
    letter-spacing: var(--tracking-caps);
    text-transform: uppercase;
    color: var(--color-text-secondary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .ds-collapse-btn {
    width: 26px;
    height: 26px;
    border-radius: var(--radius-md);
    border: 1px solid var(--color-border);
    background: var(--color-surface);
    color: var(--color-text-secondary);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    cursor: pointer;
    flex-shrink: 0;
    --wails-draggable: no-drag;
    transition:
      background-color var(--motion-state),
      color var(--motion-state),
      transform var(--motion-press);
  }

  .ds-collapse-btn:hover {
    background: var(--color-subtle);
    color: var(--color-text);
  }

  .ds-collapse-btn:active {
    transform: scale(0.95);
  }

  .ds-nav-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }

  .ds-nav-item {
    position: relative;
    border: 0;
    background: transparent;
    color: var(--color-text-secondary);
    font-family: var(--font-ui);
    font-size: var(--text-sm);
    font-weight: var(--font-weight-medium);
    height: 32px;
    padding: 0 8px;
    border-radius: var(--radius-md);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    cursor: pointer;
    text-align: left;
    width: 100%;
    min-width: 0;
    transition:
      background-color var(--motion-state),
      color var(--motion-state);
  }

  .ds-sidebar.is-collapsed .ds-nav-item {
    justify-content: center;
    padding: 0;
  }

  .ds-sidebar.is-collapsed .ds-nav-item.has-compact-badge {
    justify-content: flex-start;
    padding: 0 6px;
    gap: 4px;
  }

  .ds-nav-item:hover:not(.is-active) {
    background: var(--color-subtle);
    color: var(--color-text);
  }

  .ds-nav-item.is-active {
    background: var(--color-primary-soft);
    color: var(--color-primary-text);
    font-weight: var(--font-weight-semibold);
  }

  .ds-nav-lead {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
  }

  .ds-nav-icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    flex-shrink: 0;
  }

  .ds-nav-label {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }

  .ds-nav-badge {
    font-size: var(--text-xs);
    padding: 1px 6px;
    border-radius: 999px;
    background: var(--color-subtle);
    color: var(--color-text-secondary);
    flex-shrink: 0;
  }

  .ds-nav-badge.is-compact {
    position: static;
    margin-left: auto;
    padding: 0 4px;
    min-width: 16px;
    height: 16px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    line-height: 1;
  }

  .ds-nav-item.is-active .ds-nav-badge {
    background: var(--color-surface);
    color: var(--color-primary-text);
  }

  .ds-nav-badge.is-warn {
    background: var(--color-warn-soft);
    color: var(--color-warn);
  }

  .ds-sidebar-bottom {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding-top: 8px;
  }

  .ds-sidebar-extra {
    display: flex;
    flex-direction: column;
  }

  .ds-volume-mini {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 4px;
    padding: 6px 4px;
    border-radius: var(--radius-md);
    border: 1px solid var(--color-border);
    background: var(--color-surface);
  }

  .ds-volume-mini-pct {
    font-size: var(--text-xs);
    font-weight: var(--font-weight-semibold);
    color: var(--color-text);
    line-height: 1;
  }

  .ds-volume-mini-track {
    width: 100%;
    height: 4px;
    border-radius: 999px;
    background: var(--color-subtle);
    overflow: hidden;
  }

  .ds-volume-mini-fill {
    display: block;
    height: 100%;
    border-radius: 999px;
    background: var(--color-primary-text);
  }

  .ds-volume-mini-fill.is-warn {
    background: var(--color-warn);
  }

  .ds-volume-mini-fill.is-danger {
    background: var(--color-danger);
  }

  .ds-sidebar-footer-actions {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
  }

  .ds-sidebar-footer-actions.is-collapsed {
    flex-direction: column;
    align-items: center;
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

  @media (prefers-reduced-transparency: reduce), (prefers-contrast: more) {
    .ds-sidebar {
      background: var(--color-bg);
      backdrop-filter: none;
      -webkit-backdrop-filter: none;
    }
  }

  @media (prefers-reduced-motion: reduce) {
    .ds-sidebar,
    .ds-collapse-btn,
    .ds-nav-item {
      transition: none;
    }
    .ds-collapse-btn:active {
      transform: none;
    }
  }
</style>
