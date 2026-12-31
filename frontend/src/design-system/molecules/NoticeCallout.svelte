<script lang="ts">
  import type { Snippet } from "svelte";

  export type NoticeTone = "neutral" | "warn" | "danger" | "ok";

  interface Props {
    tone?: NoticeTone;
    title?: string;
    role?: "status" | "alert";
    class?: string;
    children?: Snippet;
    actions?: Snippet;
  }

  let {
    tone = "neutral",
    title,
    role,
    class: className = "",
    children,
    actions
  }: Props = $props();

  let toneClass = $derived(
    tone === "warn" ? "warn" : tone === "danger" ? "danger" : tone === "ok" ? "ok" : ""
  );
</script>

<div class={`callout ds-notice ${toneClass} ${className}`.trim()} {role}>
  <div class="ds-notice-body">
    {#if title}
      <div class="ds-notice-title"><strong>{title}</strong></div>
    {/if}
    {#if children}
      <div class="ds-notice-content">
        {@render children()}
      </div>
    {/if}
  </div>
  {#if actions}
    <div class="ds-notice-actions">
      {@render actions()}
    </div>
  {/if}
</div>

<style>
  .ds-notice {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--spacing-3);
  }

  .ds-notice-body {
    display: flex;
    flex-direction: column;
    gap: var(--spacing-1);
    min-width: 0;
    flex: 1;
  }

  .ds-notice-title {
    font-size: var(--text-xs);
    line-height: var(--leading-normal);
  }

  .ds-notice-content {
    display: flex;
    flex-direction: column;
    gap: 5px;
    font-size: var(--text-xs);
    line-height: var(--leading-normal);
  }

  .ds-notice-actions {
    flex-shrink: 0;
    display: flex;
    align-items: center;
    gap: var(--spacing-2);
  }
</style>
