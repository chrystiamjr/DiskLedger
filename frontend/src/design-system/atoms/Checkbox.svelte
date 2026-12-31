<script lang="ts">
  interface Props {
    checked?: boolean;
    indeterminate?: boolean;
    disabled?: boolean;
    ariaLabel?: string;
    ariaDescribedBy?: string;
    tabIndex?: 0 | -1;
    onchange?: (checked: boolean, event: Event) => void;
    onclick?: (event: MouseEvent) => void;
  }

  let {
    checked = $bindable(false),
    indeterminate = false,
    disabled = false,
    ariaLabel,
    ariaDescribedBy,
    tabIndex,
    onchange,
    onclick
  }: Props = $props();

  let inputEl = $state<HTMLInputElement | null>(null);

  $effect(() => {
    if (inputEl) {
      inputEl.indeterminate = indeterminate;
    }
  });

  function handleChange(event: Event) {
    const target = event.currentTarget as HTMLInputElement;
    checked = target.checked;
    onchange?.(target.checked, event);
  }
</script>

<span class="ds-checkbox" class:is-disabled={disabled}>
  <input
    bind:this={inputEl}
    type="checkbox"
    class="ds-checkbox-input"
    {checked}
    {disabled}
    tabindex={tabIndex}
    aria-label={ariaLabel}
    aria-describedby={ariaDescribedBy}
    {onclick}
    onchange={handleChange}
  />
  <span class="ds-checkbox-box" class:is-checked={checked || indeterminate} aria-hidden="true">
    {#if indeterminate}
      <svg width="10" height="10" viewBox="0 0 10 10" fill="none">
        <path d="M2 5H8" stroke="#FFFFFF" stroke-width="1.6" stroke-linecap="round" />
      </svg>
    {:else if checked}
      <svg width="10" height="10" viewBox="0 0 10 10" fill="none">
        <path
          d="M2 5.2L4.1 7.3L8.2 2.8"
          stroke="#FFFFFF"
          stroke-width="1.6"
          stroke-linecap="round"
          stroke-linejoin="round"
        />
      </svg>
    {/if}
  </span>
</span>

<style>
  .ds-checkbox {
    position: relative;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 24px;
    flex-shrink: 0;
  }

  .ds-checkbox-input {
    position: absolute;
    inset: 0;
    margin: 0;
    opacity: 0;
    cursor: pointer;
    z-index: 1;
  }

  .ds-checkbox-input:disabled {
    cursor: not-allowed;
  }

  .ds-checkbox-box {
    width: 15px;
    height: 15px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--color-text-tertiary);
    background: transparent;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    transition:
      background-color var(--motion-state),
      border-color var(--motion-state),
      transform var(--motion-press);
  }

  .ds-checkbox-box.is-checked {
    background: var(--color-primary);
    border-color: var(--color-primary);
  }

  .ds-checkbox-input:hover:not(:disabled) + .ds-checkbox-box:not(.is-checked) {
    border-color: var(--color-text-secondary);
  }

  .ds-checkbox-input:active:not(:disabled) + .ds-checkbox-box {
    transform: scale(0.94);
  }

  .ds-checkbox-input:focus-visible + .ds-checkbox-box {
    outline: 2px solid var(--color-primary-text);
    outline-offset: 2px;
  }

  .ds-checkbox.is-disabled {
    opacity: var(--opacity-disabled);
  }

  @media (prefers-reduced-motion: reduce) {
    .ds-checkbox-box,
    .ds-checkbox-input:active:not(:disabled) + .ds-checkbox-box {
      transition: none;
      transform: none;
    }
  }
</style>
