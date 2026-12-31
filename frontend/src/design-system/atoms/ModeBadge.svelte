<script lang="ts">
  export type ModeBadgeTone = "reversible" | "guided" | "protected" | "neutral";

  interface Props {
    tone?: ModeBadgeTone;
    label: string;
    title?: string;
    class?: string;
  }

  let { tone = "neutral", label, title, class: className = "" }: Props = $props();

  let toneClass = $derived(
    tone === "reversible"
      ? "safe"
      : tone === "guided"
        ? "warn"
        : tone === "protected"
          ? "danger"
          : ""
  );
</script>

<span class={`tag ${toneClass} ${className}`.trim()} {title}>
  {label}
</span>
