<script lang="ts">
  import type { Snippet } from "svelte";

  interface Props {
    title: string;
    subtitle?: string;
    leading?: Snippet;
    actions?: Snippet;
  }

  let { title, subtitle = "", leading, actions }: Props = $props();
</script>

<header class="ds-toolbar">
  <div class="ds-toolbar-leading">
    {#if leading}
      <div class="ds-toolbar-slot">
        {@render leading()}
      </div>
    {/if}
    <div class="ds-toolbar-titles">
      <h1 class="ds-toolbar-title">{title}</h1>
      {#if subtitle}
        <span class="ds-toolbar-subtitle">{subtitle}</span>
      {/if}
    </div>
  </div>

  {#if actions}
    <div class="ds-toolbar-actions">
      {@render actions()}
    </div>
  {/if}
</header>

<style>
  .ds-toolbar {
    height: 48px;
    padding: 0 var(--spacing-4);
    background: var(--color-surface);
    border-bottom: 1px solid var(--color-border);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--spacing-3);
    flex-shrink: 0;
    --wails-draggable: drag;
  }

  .ds-toolbar-leading {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
    flex: 1;
  }

  .ds-toolbar-slot {
    display: flex;
    align-items: center;
    gap: 6px;
    --wails-draggable: no-drag;
    flex-shrink: 0;
  }

  .ds-toolbar-titles {
    display: flex;
    align-items: baseline;
    gap: 10px;
    min-width: 0;
  }

  .ds-toolbar-title {
    margin: 0;
    font-size: var(--text-lg);
    font-weight: var(--font-weight-semibold);
    letter-spacing: var(--tracking-heading);
    color: var(--color-text);
    white-space: nowrap;
  }

  .ds-toolbar-subtitle {
    font-size: var(--text-xs);
    color: var(--color-text-tertiary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .ds-toolbar-actions {
    display: flex;
    align-items: center;
    gap: var(--spacing-2);
    flex-shrink: 0;
    --wails-draggable: no-drag;
  }
</style>
