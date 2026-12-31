<script lang="ts">
  import type { Snippet } from "svelte";
  import Checkbox from "../atoms/Checkbox.svelte";

  export type StorageBarTone = "primary" | "danger" | "muted";
  export type StorageRowIndicator = "checkbox" | "folder" | "terminal" | "lock" | "none";

  interface Props {
    title: string;
    titleTooltip?: string;
    subtitle?: string;
    subtitleTooltip?: string;
    sizeText: string;
    sizeSubtext?: string;
    sizeSubtextTitle?: string;
    sizeWarn?: boolean;
    barPercent?: number;
    barTone?: StorageBarTone;
    eligible?: boolean;
    indicator?: StorageRowIndicator;
    indicatorTitle?: string;
    checked?: boolean;
    checkboxAriaLabel?: string;
    selected?: boolean;
    tabIndex?: 0 | -1;
    rowIndex?: number;
    onSelect: () => void;
    onToggleCheck?: (checked: boolean) => void;
    onNavigate?: (key: "ArrowUp" | "ArrowDown" | "Home" | "End") => void;
    onBlockedToggle?: () => void;
    onDoubleClick?: () => void;
    onActivate?: () => void;
    trailing?: Snippet;
  }

  let {
    title,
    titleTooltip,
    subtitle,
    subtitleTooltip,
    sizeText,
    sizeSubtext,
    sizeSubtextTitle,
    sizeWarn = false,
    barPercent = 0,
    barTone = "primary",
    eligible = false,
    indicator,
    indicatorTitle,
    checked = false,
    checkboxAriaLabel,
    selected = false,
    tabIndex = 0,
    rowIndex,
    onSelect,
    onToggleCheck,
    onNavigate,
    onBlockedToggle,
    onDoubleClick,
    onActivate,
    trailing
  }: Props = $props();

  let clampedBar = $derived(barPercent > 0 ? Math.max(2, Math.min(100, barPercent)) : 0);
  let resolvedIndicator = $derived<StorageRowIndicator>(
    indicator ?? (eligible ? "checkbox" : "none")
  );

  function handleKeydown(event: KeyboardEvent) {
    if (
      event.key === "ArrowUp" ||
      event.key === "ArrowDown" ||
      event.key === "Home" ||
      event.key === "End"
    ) {
      if (onNavigate) {
        event.preventDefault();
        onNavigate(event.key);
      }
      return;
    }
    if (event.target !== event.currentTarget) return;
    if (event.key === "Enter") {
      event.preventDefault();
      onSelect();
      if (onDoubleClick) {
        onDoubleClick();
      } else {
        onActivate?.();
      }
    } else if (event.key === " ") {
      event.preventDefault();
      if (eligible && onToggleCheck) {
        onToggleCheck(!checked);
      } else {
        onSelect();
        onBlockedToggle?.();
      }
    }
  }
</script>

<div
  class="row ds-storage-row"
  class:selected
  role="row"
  aria-selected={selected}
  tabindex={tabIndex}
  data-row-index={rowIndex}
  onclick={onSelect}
  ondblclick={() => onDoubleClick?.()}
  onkeydown={handleKeydown}
>
  <div class="ds-sr-check" role="gridcell">
    {#if resolvedIndicator === "checkbox" && eligible}
      <Checkbox
        {checked}
        {tabIndex}
        ariaLabel={checkboxAriaLabel}
        onclick={(e) => e.stopPropagation()}
        onchange={(next) => onToggleCheck?.(next)}
      />
    {:else if resolvedIndicator === "folder"}
      <span class="ds-sr-indicator is-folder" title={indicatorTitle} aria-hidden="true">
        <svg width="13" height="13" viewBox="0 0 14 14" fill="none">
          <path
            d="M1.8 3.6C1.8 3.05 2.25 2.6 2.8 2.6H5.3L6.6 4.1H11.2C11.75 4.1 12.2 4.55 12.2 5.1V10.4C12.2 10.95 11.75 11.4 11.2 11.4H2.8C2.25 11.4 1.8 10.95 1.8 10.4V3.6Z"
            stroke="currentColor"
            stroke-width="1.2"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
      </span>
    {:else if resolvedIndicator === "terminal"}
      <span class="ds-sr-indicator is-terminal" title={indicatorTitle} aria-hidden="true">
        <svg width="13" height="13" viewBox="0 0 14 14" fill="none">
          <path
            d="M2.2 3.2L5.6 6.6L2.2 10M6.8 10.5H11.8"
            stroke="currentColor"
            stroke-width="1.3"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
      </span>
    {:else if resolvedIndicator === "lock"}
      <span class="ds-sr-indicator is-lock" title={indicatorTitle} aria-hidden="true">
        <svg width="13" height="13" viewBox="0 0 14 14" fill="none">
          <path
            d="M4.2 6.2V4.7C4.2 3.15 5.45 1.9 7 1.9C8.55 1.9 9.8 3.15 9.8 4.7V6.2M3.3 6.2H10.7C11.14 6.2 11.5 6.56 11.5 7V11.3C11.5 11.74 11.14 12.1 10.7 12.1H3.3C2.86 12.1 2.5 11.74 2.5 11.3V7C2.5 6.56 2.86 6.2 3.3 6.2Z"
            stroke="currentColor"
            stroke-width="1.2"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
      </span>
    {/if}
  </div>

  <div class="ds-sr-size" role="gridcell">
    <div class="ds-sr-size-val mono" class:is-warn={sizeWarn} title={sizeText}>{sizeText}</div>
  </div>

  <div class="ds-sr-main" role="gridcell">
    <div class="ds-sr-title mono" title={titleTooltip || title}>{title}</div>
    {#if sizeSubtext || subtitle}
      <div class="ds-sr-sub" title={subtitleTooltip || subtitle || sizeSubtextTitle}>
        {#if sizeSubtext}
          <span class="ds-sr-freeable mono" title={sizeSubtextTitle}>{sizeSubtext}</span>
          {#if subtitle}
            <span class="ds-sr-sep"> · </span>
          {/if}
        {/if}
        {#if subtitle}
          <span>{subtitle}</span>
        {/if}
      </div>
    {/if}
    {#if clampedBar > 0}
      <div class="ds-sr-bar-track" aria-hidden="true">
        <div
          class="ds-sr-bar-fill"
          class:is-danger={barTone === "danger"}
          class:is-muted={barTone === "muted"}
          style:width={`${clampedBar}%`}
        ></div>
      </div>
    {/if}
  </div>

  <div class="ds-sr-trailing" role="gridcell">
    {#if trailing}
      {@render trailing()}
    {/if}
  </div>
</div>

<style>
  .ds-storage-row {
    display: grid;
    grid-template-columns: 24px 96px minmax(0, 1fr) auto;
    gap: 10px;
    align-items: center;
    padding: 9px 14px;
    border-bottom: 1px solid var(--color-border);
    cursor: pointer;
    transition: background-color 120ms ease-out;
  }

  .ds-storage-row:hover {
    background: var(--color-subtle);
  }

  .ds-storage-row.selected {
    background: var(--color-primary-soft);
  }

  .ds-storage-row:focus-visible {
    outline: 2px solid var(--color-primary-text);
    outline-offset: -2px;
  }

  .ds-sr-check {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 24px;
  }

  .ds-sr-indicator {
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }

  .ds-sr-indicator.is-folder {
    color: var(--color-text-secondary);
  }

  .ds-sr-indicator.is-terminal {
    color: var(--color-warn);
  }

  .ds-sr-indicator.is-lock {
    color: var(--color-text-tertiary);
  }

  .ds-sr-size {
    text-align: right;
    min-width: 0;
    overflow: hidden;
  }

  .ds-sr-size-val {
    font-size: var(--text-sm);
    font-weight: var(--font-weight-semibold);
    color: var(--color-text);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .ds-sr-size-val.is-warn {
    color: var(--color-warn);
    font-size: var(--text-xs);
    font-weight: var(--font-weight-medium);
  }

  .ds-sr-main {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }

  .ds-sr-title {
    font-size: var(--text-sm);
    font-weight: var(--font-weight-medium);
    color: var(--color-text);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .ds-sr-sub {
    font-size: var(--text-xs);
    color: var(--color-text-tertiary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .ds-storage-row.selected .ds-sr-sub,
  .ds-storage-row.selected .ds-sr-freeable {
    color: var(--color-selected-subtext);
  }

  .ds-sr-freeable {
    color: var(--color-text-secondary);
    font-weight: var(--font-weight-medium);
  }

  .ds-sr-bar-track {
    width: 100%;
    height: 4px;
    border-radius: 999px;
    background: var(--color-subtle);
    overflow: hidden;
    margin-top: 3px;
  }

  .ds-sr-bar-fill {
    height: 100%;
    border-radius: 999px;
    background: var(--color-primary-text);
    transition: width var(--motion-panel);
  }

  .ds-sr-bar-fill.is-danger {
    background: var(--color-danger);
  }

  .ds-sr-bar-fill.is-muted {
    background: var(--color-text-tertiary);
    opacity: 0.65;
  }

  .ds-sr-trailing {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 6px;
    flex-shrink: 0;
  }

  @media (prefers-reduced-motion: reduce) {
    .ds-storage-row,
    .ds-sr-bar-fill {
      transition: none;
    }
  }
</style>
