<script lang="ts">
  import type { Snippet } from "svelte";

  export type ButtonVariant = "primary" | "secondary" | "danger" | "subtle";

  interface Props {
    variant?: ButtonVariant;
    type?: "button" | "submit" | "reset";
    disabled?: boolean;
    title?: string;
    ariaLabel?: string;
    tabIndex?: 0 | -1;
    class?: string;
    element?: HTMLButtonElement | null;
    onclick?: (event: MouseEvent) => void;
    children?: Snippet;
  }

  let {
    variant = "secondary",
    type = "button",
    disabled = false,
    title,
    ariaLabel,
    tabIndex,
    class: className = "",
    element = $bindable(null),
    onclick,
    children
  }: Props = $props();

  let variantClass = $derived(
    variant === "primary"
      ? "btn-primary"
      : variant === "danger"
        ? "btn-danger"
        : variant === "subtle"
          ? "btn-subtle"
          : ""
  );
</script>

<button
  bind:this={element}
  {type}
  {disabled}
  {title}
  tabindex={tabIndex}
  aria-label={ariaLabel}
  class={`btn ${variantClass} ${className}`.trim()}
  {onclick}
>
  {#if children}
    {@render children()}
  {/if}
</button>
