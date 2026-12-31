<script lang="ts">
  interface Props {
    command: string;
    copyLabel: string;
    copiedLabel?: string;
    copyFailedLabel?: string;
    copyAriaLabel?: string;
    onCopy: (command: string) => Promise<boolean> | boolean;
  }

  let {
    command,
    copyLabel,
    copiedLabel,
    copyFailedLabel,
    copyAriaLabel,
    onCopy
  }: Props = $props();

  let copied = $state(false);
  let copyFailed = $state(false);
  let liveStatus = $state("");
  let timer: ReturnType<typeof setTimeout> | null = null;

  async function handleCopy() {
    if (timer) {
      clearTimeout(timer);
      timer = null;
    }
    const ok = await onCopy(command);
    if (ok) {
      copied = true;
      copyFailed = false;
      liveStatus = copiedLabel || copyLabel;
    } else {
      copied = false;
      copyFailed = true;
      liveStatus = copyFailedLabel || "Failed to copy command";
    }
    timer = setTimeout(() => {
      copied = false;
      copyFailed = false;
      liveStatus = "";
      timer = null;
    }, 1800);
  }

  $effect(() => {
    return () => {
      if (timer) clearTimeout(timer);
    };
  });
</script>

<div class="ds-command-row">
  <code class="ds-command-text mono" title={command}>{command}</code>
  <button
    type="button"
    class="btn btn-subtle btn-cmd-copy"
    class:is-copied={copied}
    class:is-failed={copyFailed}
    aria-label={copyAriaLabel || `${copyLabel}: ${command}`}
    onclick={handleCopy}
  >
    {copied && copiedLabel ? copiedLabel : copyFailed && copyFailedLabel ? copyFailedLabel : copyLabel}
  </button>
  <span class="sr-only" aria-live="polite">{liveStatus}</span>
</div>

<style>
  .ds-command-row {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--spacing-2);
    padding: 7px 10px;
    border-radius: var(--radius-md);
    background: var(--color-bg);
    border: 1px solid var(--color-border);
    min-width: 0;
  }

  .ds-command-text {
    font-size: var(--text-xs);
    color: var(--color-text);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    line-height: var(--leading-normal);
    padding-top: 3px;
    user-select: text;
    flex: 1;
    min-width: 0;
  }

  .btn-cmd-copy {
    height: 24px;
    min-width: 124px;
    padding: 0 8px;
    border-radius: var(--radius-sm);
    flex-shrink: 0;
  }

  .btn-cmd-copy.is-copied {
    background: var(--color-ok-soft);
    border-color: transparent;
    color: var(--color-ok);
  }

  .btn-cmd-copy.is-failed {
    background: var(--color-danger-soft);
    border-color: transparent;
    color: var(--color-danger-text);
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
</style>
