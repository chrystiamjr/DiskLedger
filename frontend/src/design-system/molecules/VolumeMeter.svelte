<script lang="ts">
  interface Props {
    label: string;
    summary: string;
    percent: number | null;
    tooltip?: string;
  }

  let { label, summary, percent, tooltip }: Props = $props();

  let clamped = $derived(
    percent == null || !Number.isFinite(percent) ? null : Math.max(0, Math.min(100, Math.round(percent)))
  );

  let severity = $derived(
    clamped == null ? "normal" : clamped >= 90 ? "danger" : clamped >= 75 ? "warn" : "normal"
  );
</script>

<div
  class="ds-volume-meter"
  role="progressbar"
  aria-label={tooltip || `${label}: ${summary}`}
  aria-valuemin={0}
  aria-valuemax={100}
  aria-valuenow={clamped ?? undefined}
  title={tooltip}
>
  <div class="ds-vm-head">
    <span class="ds-vm-label">{label}</span>
    <span class="ds-vm-pct mono">{clamped == null ? "—" : `${clamped}%`}</span>
  </div>

  <div class="ds-vm-track" aria-hidden="true">
    <div
      class="ds-vm-fill"
      class:is-warn={severity === "warn"}
      class:is-danger={severity === "danger"}
      style:width={`${clamped ?? 0}%`}
    ></div>
  </div>

  <div class="ds-vm-summary mono">{summary}</div>
</div>

<style>
  .ds-volume-meter {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 10px 12px;
    border-radius: var(--radius-md);
    background: var(--color-surface);
    border: 1px solid var(--color-border);
  }

  .ds-vm-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--spacing-2);
  }

  .ds-vm-label {
    font-size: var(--text-xs);
    font-weight: var(--font-weight-semibold);
    color: var(--color-text);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .ds-vm-pct {
    font-size: var(--text-xs);
    font-weight: var(--font-weight-medium);
    color: var(--color-text-secondary);
    flex-shrink: 0;
  }

  .ds-vm-track {
    width: 100%;
    height: 5px;
    border-radius: 999px;
    background: var(--color-subtle);
    overflow: hidden;
  }

  .ds-vm-fill {
    height: 100%;
    border-radius: 999px;
    background: var(--color-primary-text);
    transition: width var(--motion-panel);
  }

  .ds-vm-fill.is-warn {
    background: var(--color-warn);
  }

  .ds-vm-fill.is-danger {
    background: var(--color-danger);
  }

  .ds-vm-summary {
    font-size: var(--text-xs);
    color: var(--color-text-tertiary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  @media (prefers-reduced-motion: reduce) {
    .ds-vm-fill {
      transition: none;
    }
  }
</style>
