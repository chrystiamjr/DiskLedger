<script lang="ts">
  import { untrack } from "svelte";
  import { shortenHomePath } from "../lib/format";
  import { translate, type MessageKey } from "../lib/i18n";
  import type { LanguagePreference, Locale, Settings } from "../lib/types";

  interface Props {
    locale: Locale;
    settings: Settings;
    homeDir: string;
    saving: boolean;
    errorMessage: string | null;
    onSave: (next: Settings) => void;
    onReset: () => void;
    onSelectDirectory: () => Promise<string>;
    onPreviewLanguage: (pref: LanguagePreference) => void;
  }

  let {
    locale,
    settings,
    homeDir,
    saving,
    errorMessage,
    onSave,
    onReset,
    onSelectDirectory,
    onPreviewLanguage
  }: Props = $props();

  const t = (key: MessageKey, params?: Record<string, string | number>) =>
    translate(locale, key, params);

  let draft = $state<Settings>(untrack(() => $state.snapshot(settings)));
  let customRootInput = $state("");
  let excludedInput = $state(untrack(() => settings.excludedPatterns.join(", ")));
  let dumpFoldersInput = $state(untrack(() => settings.dumpScanFolders.join("\n")));

  $effect(() => {
    draft = $state.snapshot(settings);
    excludedInput = settings.excludedPatterns.join(", ");
    dumpFoldersInput = settings.dumpScanFolders.join("\n");
  });

  function addCustomRoot(path: string) {
    const trimmed = path.trim();
    if (!trimmed) return;
    if (!draft.customRoots.includes(trimmed)) {
      draft = { ...draft, customRoots: [...draft.customRoots, trimmed] };
    }
  }

  async function handlePickFolder() {
    const picked = await onSelectDirectory();
    if (picked) {
      addCustomRoot(picked);
    }
  }

  function handleAddManualRoot() {
    addCustomRoot(customRootInput);
    customRootInput = "";
  }

  function removeCustomRoot(path: string) {
    draft = {
      ...draft,
      customRoots: draft.customRoots.filter((item) => item !== path)
    };
  }

  function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    if (customRootInput.trim()) {
      addCustomRoot(customRootInput);
      customRootInput = "";
    }
    const excludedPatterns = excludedInput
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    const dumpScanFolders = dumpFoldersInput
      .split(/\r?\n/)
      .map((s) => s.trim())
      .filter(Boolean);

    const snapshot = $state.snapshot(draft);
    onSave({
      ...snapshot,
      excludedPatterns,
      dumpScanFolders
    });
  }
</script>

<section class="settings-shell">
  <form class="settings-form" onsubmit={handleSubmit}>
    <div class="settings-header">
      <div>
        <h1 class="page-title">{t("settings.title")}</h1>
        <p class="page-sub">
          {t("settings.subtitlePrefix")} <span class="mono">~/.config/diskledger/settings.json</span>.
          {t("settings.subtitleSuffix")}
        </p>
      </div>
    </div>

    {#if errorMessage}
      <div class="error-banner" role="alert">{errorMessage}</div>
    {/if}

    <div class="section">
      <h2 class="section-title">{t("settings.sectionGeneral")}</h2>
      <div class="group">
        <div class="row-item">
          <div>
            <div class="item-label">{t("settings.languageLabel")}</div>
            <div class="item-desc">{t("settings.languageDesc")}</div>
          </div>
          <select
            class="select-input"
            bind:value={draft.language}
            onchange={() => onPreviewLanguage(draft.language)}
            aria-label={t("settings.languageLabel")}
          >
            <option value="auto">{t("settings.languageAuto")}</option>
            <option value="en-US">{t("settings.languageEnUS")}</option>
            <option value="pt-BR">{t("settings.languagePtBR")}</option>
          </select>
        </div>
      </div>
    </div>

    <div class="section">
      <h2 class="section-title">{t("settings.sectionWhat")}</h2>
      <div class="group">
        <label class="row-item">
          <div>
            <div class="item-label">{t("settings.presetDocker")}</div>
            <div class="item-desc mono">{t("settings.presetDockerDesc")}</div>
          </div>
          <input type="checkbox" bind:checked={draft.presets.docker} />
        </label>

        <label class="row-item">
          <div>
            <div class="item-label">{t("settings.presetSimulators")}</div>
            <div class="item-desc">{t("settings.presetSimulatorsDesc")}</div>
          </div>
          <input type="checkbox" bind:checked={draft.presets.simulators} />
        </label>

        <label class="row-item">
          <div>
            <div class="item-label">{t("settings.presetAiModels")}</div>
            <div class="item-desc">{t("settings.presetAiModelsDesc")}</div>
          </div>
          <input type="checkbox" bind:checked={draft.presets.aiModels} />
        </label>

        <label class="row-item">
          <div>
            <div class="item-label">{t("settings.presetPackageStores")}</div>
            <div class="item-desc">{t("settings.presetPackageStoresDesc")}</div>
          </div>
          <input type="checkbox" bind:checked={draft.presets.packageStores} />
        </label>

        <label class="row-item">
          <div>
            <div class="item-label">{t("settings.presetAgentWorktrees")}</div>
            <div class="item-desc">{t("settings.presetAgentWorktreesDesc")}</div>
          </div>
          <input type="checkbox" bind:checked={draft.presets.agentWorktrees} />
        </label>

        <label class="row-item">
          <div>
            <div class="item-label">{t("settings.presetApps")}</div>
            <div class="item-desc mono">{t("settings.presetAppsDesc")}</div>
          </div>
          <input type="checkbox" bind:checked={draft.presets.applications} />
        </label>

        <label class="row-item">
          <div>
            <div class="item-label">{t("settings.presetBuildCaches")}</div>
            <div class="item-desc">{t("settings.presetBuildCachesDesc")}</div>
          </div>
          <input type="checkbox" bind:checked={draft.presets.buildCaches} />
        </label>

        <label class="row-item">
          <div>
            <div class="item-label">{t("settings.presetUserCaches")}</div>
            <div class="item-desc mono">{t("settings.presetUserCachesDesc")}</div>
          </div>
          <input type="checkbox" bind:checked={draft.presets.userCaches} />
        </label>

        <label class="row-item">
          <div>
            <div class="item-label">{t("settings.presetPersonal")}</div>
            <div class="item-desc mono">{t("settings.presetPersonalDesc")}</div>
          </div>
          <input type="checkbox" bind:checked={draft.presets.personalFolders} />
        </label>

        <label class="row-item">
          <div>
            <div class="item-label">{t("settings.presetDumps")}</div>
            <div class="item-desc">{t("settings.presetDumpsDesc")}</div>
          </div>
          <input type="checkbox" bind:checked={draft.presets.hprofDumps} />
        </label>
      </div>
    </div>

    <div class="section">
      <h2 class="section-title">{t("settings.sectionWhere")}</h2>
      <div class="group">
        <div class="row-item stack">
          <div class="row-head">
            <div>
              <div class="item-label">{t("settings.customRootsLabel")}</div>
              <div class="item-desc">{t("settings.customRootsDesc")}</div>
            </div>
            <button type="button" class="btn" onclick={handlePickFolder}>
              {t("settings.btnAddFolder")}
            </button>
          </div>

          <div class="manual-row">
            <input
              type="text"
              class="text-input mono"
              placeholder={t("settings.customRootPlaceholder")}
              bind:value={customRootInput}
              onkeydown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  handleAddManualRoot();
                }
              }}
            />
            <button type="button" class="btn btn-subtle" onclick={handleAddManualRoot}>
              {t("settings.btnInclude")}
            </button>
          </div>

          {#if draft.customRoots.length > 0}
            <div class="chips">
              {#each draft.customRoots as root (root)}
                <span class="chip mono">
                  <span title={root}>{shortenHomePath(root, homeDir)}</span>
                  <button
                    type="button"
                    class="chip-remove"
                    onclick={() => removeCustomRoot(root)}
                    aria-label={t("settings.removeRootAria", { path: root })}
                  >
                    ×
                  </button>
                </span>
              {/each}
            </div>
          {/if}
        </div>

        <div class="row-item">
          <div>
            <div class="item-label">{t("settings.excludedLabel")}</div>
            <div class="item-desc">{t("settings.excludedDesc")}</div>
          </div>
          <input
            type="text"
            class="text-input mono narrow-text"
            bind:value={excludedInput}
            aria-label={t("settings.excludedLabel")}
          />
        </div>

        <div class="row-item stack">
          <div>
            <div class="item-label">{t("settings.dumpFoldersLabel")}</div>
            <div class="item-desc">{t("settings.dumpFoldersDesc")}</div>
          </div>
          <textarea
            class="textarea-input mono"
            rows="3"
            bind:value={dumpFoldersInput}
            aria-label={t("settings.dumpFoldersLabel")}
          ></textarea>
        </div>
      </div>
    </div>

    <div class="section">
      <h2 class="section-title">{t("settings.sectionLimits")}</h2>
      <div class="group">
        <div class="row-item">
          <div>
            <div class="item-label">{t("settings.budgetLabel")}</div>
            <div class="item-desc">{t("settings.budgetDesc")}</div>
          </div>
          <div class="num-unit">
            <input type="number" required min="5" max="3600" bind:value={draft.budgetSeconds} />
            <span class="mono unit">s</span>
          </div>
        </div>

        <div class="row-item">
          <div>
            <div class="item-label">{t("settings.timeoutLabel")}</div>
            <div class="item-desc">{t("settings.timeoutDesc")}</div>
          </div>
          <div class="num-unit">
            <input type="number" required min="1" max="3600" bind:value={draft.areaTimeoutSeconds} />
            <span class="mono unit">s</span>
          </div>
        </div>

        <div class="row-item">
          <div>
            <div class="item-label">{t("settings.depthLabel")}</div>
            <div class="item-desc">{t("settings.depthDesc")}</div>
          </div>
          <select class="select-input" bind:value={draft.overviewDepth}>
            <option value={0}>{t("settings.depth0")}</option>
            <option value={1}>{t("settings.depth1")}</option>
          </select>
        </div>

        <div class="row-item">
          <div>
            <div class="item-label">{t("settings.maxChildrenLabel")}</div>
            <div class="item-desc">{t("settings.maxChildrenDesc")}</div>
          </div>
          <div class="num-unit">
            <input type="number" required min="10" max="2000" bind:value={draft.maxChildren} />
          </div>
        </div>

        <div class="row-item">
          <div>
            <div class="item-label">{t("settings.minDisplayLabel")}</div>
            <div class="item-desc">{t("settings.minDisplayDesc")}</div>
          </div>
          <div class="num-unit">
            <input type="number" required min="0" max="1048576" bind:value={draft.minDisplayMiB} />
            <span class="mono unit">MiB</span>
          </div>
        </div>
      </div>
    </div>

    <div class="section">
      <h2 class="section-title">{t("settings.sectionLarge")}</h2>
      <div class="group">
        <div class="row-item">
          <div>
            <div class="item-label">{t("settings.largeFileLabel")}</div>
            <div class="item-desc">{t("settings.largeFileDesc")}</div>
          </div>
          <div class="num-unit">
            <input type="number" required min="1" max="1048576" bind:value={draft.largeFileMiB} />
            <span class="mono unit">MiB</span>
          </div>
        </div>

        <label class="row-item">
          <div>
            <div class="item-label">{t("settings.includeLargeLabel")}</div>
            <div class="item-desc">{t("settings.includeLargeDesc")}</div>
          </div>
          <input type="checkbox" bind:checked={draft.includeLargeFilesByDefault} />
        </label>

        <div class="row-item">
          <div>
            <div class="item-label">{t("settings.dumpMinSizeLabel")}</div>
            <div class="item-desc">{t("settings.dumpMinSizeDesc")}</div>
          </div>
          <div class="num-unit">
            <input type="number" required min="0" max="1048576" bind:value={draft.dumpMinSizeMB} />
            <span class="mono unit">MB</span>
          </div>
        </div>

        <div class="row-item">
          <div>
            <div class="item-label">{t("settings.dumpMinAgeLabel")}</div>
            <div class="item-desc">{t("settings.dumpMinAgeDesc")}</div>
          </div>
          <div class="num-unit">
            <input type="number" required min="0" max="36500" bind:value={draft.dumpMinAgeDays} />
            <span class="mono unit">{t("settings.unitDays")}</span>
          </div>
        </div>

        <label class="row-item">
          <div>
            <div class="item-label">{t("settings.appDetectionLabel")}</div>
            <div class="item-desc">{t("settings.appDetectionDesc")}</div>
          </div>
          <input type="checkbox" bind:checked={draft.appDetection} />
        </label>
      </div>
    </div>

    <footer class="settings-footer">
      <button type="button" class="btn" disabled={saving} onclick={onReset}>
        {t("settings.btnReset")}
      </button>
      <button type="submit" class="btn btn-primary" disabled={saving}>
        {saving ? t("settings.btnSaving") : t("settings.btnSave")}
      </button>
    </footer>
  </form>
</section>

<style>
  .settings-shell {
    flex: 1;
    overflow-y: auto;
    background: var(--canvas);
    padding: 20px 24px 32px;
  }

  .settings-form {
    max-width: 760px;
    margin: 0 auto;
    display: flex;
    flex-direction: column;
    gap: 20px;
  }

  .page-title {
    margin: 0;
    font-size: 16px;
    font-weight: 600;
    color: var(--text-primary);
  }

  .page-sub {
    margin: 3px 0 0;
    font-size: 12px;
    color: var(--text-secondary);
  }

  .error-banner {
    padding: 9px 12px;
    border-radius: 7px;
    background: var(--danger-bg);
    border: 1px solid var(--danger-border);
    color: var(--danger);
    font-size: 12px;
  }

  .section {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .section-title {
    margin: 0;
    font-size: 12.5px;
    font-weight: 600;
    color: var(--text-secondary);
  }

  .group {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: 8px;
    overflow: hidden;
  }

  .row-item {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    padding: 10px 14px;
    border-bottom: 1px solid var(--border);
  }

  .row-item:last-child {
    border-bottom: 0;
  }

  .row-item.stack {
    flex-direction: column;
    align-items: stretch;
    gap: 10px;
  }

  .row-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  .item-label {
    font-size: 12.5px;
    font-weight: 500;
    color: var(--text-primary);
  }

  .item-desc {
    font-size: 11.5px;
    color: var(--text-secondary);
    margin-top: 2px;
  }

  .manual-row {
    display: flex;
    gap: 8px;
  }

  .text-input,
  .textarea-input,
  .select-input,
  input[type="number"] {
    font: inherit;
    font-size: 12px;
    padding: 5px 8px;
    border-radius: 5px;
    border: 1px solid var(--border-strong);
    background: var(--canvas);
    color: var(--text-primary);
  }

  .text-input {
    flex: 1;
    min-width: 0;
  }

  .narrow-text {
    flex: 0 0 230px;
  }

  .textarea-input {
    width: 100%;
    resize: vertical;
  }

  .num-unit {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex-shrink: 0;
  }

  input[type="number"] {
    width: 88px;
    text-align: right;
    font-family: var(--font-mono);
    font-variant-numeric: tabular-nums;
  }

  .unit {
    font-size: 11.5px;
    color: var(--text-secondary);
    min-width: 24px;
  }

  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .chip {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 3px 8px;
    border-radius: 5px;
    background: var(--canvas);
    border: 1px solid var(--border);
    font-size: 11.5px;
    color: var(--text-primary);
  }

  .chip-remove {
    border: 0;
    background: transparent;
    color: var(--text-secondary);
    cursor: pointer;
    padding: 0 2px;
    font-size: 13px;
    line-height: 1;
  }

  .chip-remove:hover {
    color: var(--danger);
  }

  .settings-footer {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding-top: 4px;
  }
</style>
