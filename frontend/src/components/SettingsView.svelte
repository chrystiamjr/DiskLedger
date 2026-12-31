<script lang="ts">
  import { tick, untrack } from "svelte";
  import { Button, Checkbox, NoticeCallout } from "../design-system";
  import { shortenHomePath } from "../lib/paths";
  import { translate, type MessageKey } from "../lib/i18n";
  import type { LanguagePreference, Locale, Settings, ThemeMode } from "../lib/types";

  interface Props {
    locale: Locale;
    settings: Settings;
    homeDir: string;
    saving: boolean;
    errorMessage: string | null;
    hasScanned?: boolean;
    themePreference?: "auto" | ThemeMode;
    onChangeTheme?: (pref: "auto" | ThemeMode) => void;
    onPreviewTheme?: (pref: "auto" | ThemeMode | null) => void;
    onSave: (next: Settings) => void;
    onSaveAndRescan?: (next: Settings) => void;
    onReset: () => void;
    onSelectDirectory: () => Promise<string>;
    onPreviewLanguage: (pref: LanguagePreference) => void;
    onDirtyChange?: (dirty: boolean) => void;
  }

  let {
    locale,
    settings,
    homeDir,
    saving,
    errorMessage,
    hasScanned = false,
    themePreference = "auto",
    onChangeTheme,
    onPreviewTheme,
    onSave,
    onSaveAndRescan,
    onReset,
    onSelectDirectory,
    onPreviewLanguage,
    onDirtyChange
  }: Props = $props();

  const t = (key: MessageKey, params?: Record<string, string | number>) =>
    translate(locale, key, params);

  let activeSectionTab = $state<"basic" | "advanced">("basic");
  let confirmReset = $state(false);
  let validationError = $state<string | null>(null);
  let fieldErrors = $state<Record<string, string>>({});
  let draft = $state<Settings>(untrack(() => $state.snapshot(settings)));
  let draftTheme = $derived<"auto" | ThemeMode>(themePreference);
  let customRootInput = $state("");
  let excludedInput = $state(untrack(() => settings.excludedPatterns.join(", ")));
  let dumpFoldersInput = $state(untrack(() => settings.dumpScanFolders.join("\n")));
  let resetTriggerBtnEl = $state<HTMLButtonElement | null>(null);
  let cancelResetBtnEl = $state<HTMLButtonElement | null>(null);

  $effect(() => {
    draft = $state.snapshot(settings);
    customRootInput = "";
    excludedInput = settings.excludedPatterns.join(", ");
    dumpFoldersInput = settings.dumpScanFolders.join("\n");
    confirmReset = false;
    fieldErrors = {};
    validationError = null;
  });

  $effect(() => {
    if (confirmReset && cancelResetBtnEl) {
      cancelResetBtnEl.focus();
    }
  });

  let isDirty = $derived.by(() => {
    const baseExcluded = settings.excludedPatterns.join(", ");
    const baseDumps = settings.dumpScanFolders.join("\n");
    if (draftTheme !== themePreference) return true;
    if (excludedInput !== baseExcluded || dumpFoldersInput !== baseDumps) return true;
    if (customRootInput.trim() !== "") return true;
    return JSON.stringify(draft) !== JSON.stringify(settings);
  });

  $effect(() => {
    onDirtyChange?.(isDirty);
  });

  function discardChanges() {
    draft = $state.snapshot(settings);
    draftTheme = themePreference;
    customRootInput = "";
    excludedInput = settings.excludedPatterns.join(", ");
    dumpFoldersInput = settings.dumpScanFolders.join("\n");
    fieldErrors = {};
    validationError = null;
    onPreviewLanguage(settings.language);
    onPreviewTheme?.(null);
  }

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

  function handleConfirmReset() {
    confirmReset = false;
    draftTheme = "auto";
    onPreviewTheme?.(null);
    onChangeTheme?.("auto");
    onReset();
  }

  function handleCancelReset() {
    confirmReset = false;
    queueMicrotask(() => resetTriggerBtnEl?.focus());
  }

  function buildValidatedPayload(): { payload: Settings | null; firstFailedId: string | null } {
    const fieldChecks: Array<{ id: string; val: number; min: number; max: number }> = [
      { id: "setting-budget", val: draft.budgetSeconds, min: 5, max: 3600 },
      { id: "setting-timeout", val: draft.areaTimeoutSeconds, min: 1, max: 3600 },
      { id: "setting-max-children", val: draft.maxChildren, min: 10, max: 2000 },
      { id: "setting-min-display", val: draft.minDisplayMiB, min: 0, max: 1048576 },
      { id: "setting-large-mib", val: draft.largeFileMiB, min: 1, max: 1048576 },
      { id: "setting-dump-min-size", val: draft.dumpMinSizeMB, min: 0, max: 1048576 },
      { id: "setting-dump-min-age", val: draft.dumpMinAgeDays, min: 0, max: 36500 }
    ];
    const nextErrors: Record<string, string> = {};
    let firstFailedId: string | null = null;
    for (const check of fieldChecks) {
      if (!Number.isFinite(check.val) || check.val < check.min || check.val > check.max) {
        nextErrors[check.id] = t("settings.fieldRangeError", { min: check.min, max: check.max });
        if (!firstFailedId) firstFailedId = check.id;
      }
    }
    if (firstFailedId) {
      fieldErrors = nextErrors;
      validationError = t("settings.validationError");
      activeSectionTab = "advanced";
      return { payload: null, firstFailedId };
    }
    fieldErrors = {};
    validationError = null;
    const pendingRoot = customRootInput.trim();
    const mergedCustomRoots =
      pendingRoot && !draft.customRoots.includes(pendingRoot)
        ? [...draft.customRoots, pendingRoot]
        : [...draft.customRoots];
    const excludedPatterns = excludedInput
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    const dumpScanFolders = dumpFoldersInput
      .split(/\r?\n/)
      .map((s) => s.trim())
      .filter(Boolean);

    const snapshot = $state.snapshot(draft);
    return {
      firstFailedId: null,
      payload: {
        ...snapshot,
        customRoots: mergedCustomRoots,
        excludedPatterns,
        dumpScanFolders
      }
    };
  }

  function commitThemeSelection() {
    if (draftTheme !== themePreference) {
      onChangeTheme?.(draftTheme);
    }
    onPreviewTheme?.(null);
  }

  async function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    const { payload, firstFailedId } = buildValidatedPayload();
    if (!payload) {
      if (firstFailedId) {
        await tick();
        document.getElementById(firstFailedId)?.focus();
      }
      return;
    }
    commitThemeSelection();
    onSave(payload);
  }

  async function handleSaveRescanClick() {
    const { payload, firstFailedId } = buildValidatedPayload();
    if (!payload) {
      if (firstFailedId) {
        await tick();
        document.getElementById(firstFailedId)?.focus();
      }
      return;
    }
    if (onSaveAndRescan) {
      commitThemeSelection();
      onSaveAndRescan(payload);
    }
  }
</script>

<section class="settings-shell">
  <form class="settings-form" novalidate onsubmit={handleSubmit}>
    <div class="settings-scroll">
      <div class="settings-inner">
        <div class="settings-header">
          <p class="page-sub">
            {t("settings.subtitlePrefix")} <span class="mono">~/.config/diskledger/settings.json</span>.
            {t("settings.subtitleSuffix")}
          </p>

          <div class="settings-tabs" role="group" aria-label={t("settings.title")}>
            <button
              type="button"
              class="settings-tab"
              class:is-active={activeSectionTab === "basic"}
              aria-pressed={activeSectionTab === "basic"}
              onclick={() => (activeSectionTab = "basic")}
            >
              {t("settings.tabBasic")}
            </button>
            <button
              type="button"
              class="settings-tab"
              class:is-active={activeSectionTab === "advanced"}
              aria-pressed={activeSectionTab === "advanced"}
              onclick={() => (activeSectionTab = "advanced")}
            >
              {t("settings.tabAdvanced")}
            </button>
          </div>
        </div>

        {#if errorMessage || validationError}
          <NoticeCallout tone="danger" role="alert">
            <span>{validationError || errorMessage}</span>
          </NoticeCallout>
        {/if}

        {#if activeSectionTab === "basic"}
          <div class="section">
            <h2 class="section-title">{t("settings.sectionGeneral")}</h2>
            <div class="group">
              <div class="row-item">
                <div>
                  <label class="item-label" for="setting-language">{t("settings.languageLabel")}</label>
                  <div class="item-desc" id="desc-language">{t("settings.languageDesc")}</div>
                </div>
                <select
                  id="setting-language"
                  class="select-input"
                  bind:value={draft.language}
                  onchange={() => onPreviewLanguage(draft.language)}
                  aria-describedby="desc-language"
                >
                  <option value="auto">{t("settings.languageAuto")}</option>
                  <option value="en-US">{t("settings.languageEnUS")}</option>
                  <option value="pt-BR">{t("settings.languagePtBR")}</option>
                </select>
              </div>

              {#if onChangeTheme}
                <div class="row-item">
                  <div>
                    <label class="item-label" for="setting-appearance">{t("settings.appearanceLabel")}</label>
                    <div class="item-desc" id="desc-appearance">{t("settings.appearanceDesc")}</div>
                  </div>
                  <select
                    id="setting-appearance"
                    class="select-input"
                    bind:value={draftTheme}
                    onchange={() => onPreviewTheme?.(draftTheme)}
                    aria-describedby="desc-appearance"
                  >
                    <option value="auto">{t("topbar.themeAuto")}</option>
                    <option value="light">{t("topbar.themeLight")}</option>
                    <option value="dark">{t("topbar.themeDark")}</option>
                  </select>
                </div>
              {/if}
            </div>
          </div>

          <div class="section">
            <h2 class="section-title">{t("settings.groupRuntimes")}</h2>
            <div class="group">
              <label class="row-item">
                <div>
                  <div class="item-label">{t("settings.presetDocker")}</div>
                  <div class="item-desc mono" id="desc-docker">{t("settings.presetDockerDesc")}</div>
                </div>
                <Checkbox bind:checked={draft.presets.docker} ariaLabel={t("settings.presetDocker")} ariaDescribedBy="desc-docker" />
              </label>

              <label class="row-item">
                <div>
                  <div class="item-label">{t("settings.presetSimulators")}</div>
                  <div class="item-desc" id="desc-sim">{t("settings.presetSimulatorsDesc")}</div>
                </div>
                <Checkbox bind:checked={draft.presets.simulators} ariaLabel={t("settings.presetSimulators")} ariaDescribedBy="desc-sim" />
              </label>

              <label class="row-item">
                <div>
                  <div class="item-label">{t("settings.presetAiModels")}</div>
                  <div class="item-desc" id="desc-ai">{t("settings.presetAiModelsDesc")}</div>
                </div>
                <Checkbox bind:checked={draft.presets.aiModels} ariaLabel={t("settings.presetAiModels")} ariaDescribedBy="desc-ai" />
              </label>
            </div>
          </div>

          <div class="section">
            <h2 class="section-title">{t("settings.groupCaches")}</h2>
            <div class="group">
              <label class="row-item">
                <div>
                  <div class="item-label">{t("settings.presetPackageStores")}</div>
                  <div class="item-desc" id="desc-pkg">{t("settings.presetPackageStoresDesc")}</div>
                </div>
                <Checkbox bind:checked={draft.presets.packageStores} ariaLabel={t("settings.presetPackageStores")} ariaDescribedBy="desc-pkg" />
              </label>

              <label class="row-item">
                <div>
                  <div class="item-label">{t("settings.presetAgentWorktrees")}</div>
                  <div class="item-desc" id="desc-wt">{t("settings.presetAgentWorktreesDesc")}</div>
                </div>
                <Checkbox bind:checked={draft.presets.agentWorktrees} ariaLabel={t("settings.presetAgentWorktrees")} ariaDescribedBy="desc-wt" />
              </label>

              <label class="row-item">
                <div>
                  <div class="item-label">{t("settings.presetBuildCaches")}</div>
                  <div class="item-desc" id="desc-build">{t("settings.presetBuildCachesDesc")}</div>
                </div>
                <Checkbox bind:checked={draft.presets.buildCaches} ariaLabel={t("settings.presetBuildCaches")} ariaDescribedBy="desc-build" />
              </label>

              <label class="row-item">
                <div>
                  <div class="item-label">{t("settings.presetUserCaches")}</div>
                  <div class="item-desc mono" id="desc-ucache">{t("settings.presetUserCachesDesc")}</div>
                </div>
                <Checkbox bind:checked={draft.presets.userCaches} ariaLabel={t("settings.presetUserCaches")} ariaDescribedBy="desc-ucache" />
              </label>
            </div>
          </div>

          <div class="section">
            <h2 class="section-title">{t("settings.groupSystem")}</h2>
            <div class="group">
              <label class="row-item">
                <div>
                  <div class="item-label">{t("settings.presetApps")}</div>
                  <div class="item-desc mono" id="desc-apps">{t("settings.presetAppsDesc")}</div>
                </div>
                <Checkbox bind:checked={draft.presets.applications} ariaLabel={t("settings.presetApps")} ariaDescribedBy="desc-apps" />
              </label>

              <label class="row-item">
                <div>
                  <div class="item-label">{t("settings.presetPersonal")}</div>
                  <div class="item-desc mono" id="desc-personal">{t("settings.presetPersonalDesc")}</div>
                </div>
                <Checkbox bind:checked={draft.presets.personalFolders} ariaLabel={t("settings.presetPersonal")} ariaDescribedBy="desc-personal" />
              </label>

              <label class="row-item">
                <div>
                  <div class="item-label">{t("settings.presetDumps")}</div>
                  <div class="item-desc" id="desc-dumps">{t("settings.presetDumpsDesc")}</div>
                </div>
                <Checkbox bind:checked={draft.presets.hprofDumps} ariaLabel={t("settings.presetDumps")} ariaDescribedBy="desc-dumps" />
              </label>
            </div>
          </div>
        {:else}
          <div class="section">
            <h2 class="section-title">{t("settings.sectionWhere")}</h2>
            <div class="group">
              <div class="row-item stack">
                <div class="row-head">
                  <div>
                    <label class="item-label" for="setting-custom-root">{t("settings.customRootsLabel")}</label>
                    <div class="item-desc" id="desc-custom-root">{t("settings.customRootsDesc")}</div>
                  </div>
                  <Button variant="secondary" onclick={handlePickFolder}>
                    {t("settings.btnAddFolder")}
                  </Button>
                </div>

                <div class="manual-row">
                  <input
                    id="setting-custom-root"
                    type="text"
                    class="text-input mono"
                    placeholder={t("settings.customRootPlaceholder")}
                    aria-label={t("settings.customRootInputAria")}
                    aria-describedby="desc-custom-root"
                    bind:value={customRootInput}
                    onkeydown={(e) => {
                      if (e.key === "Enter") {
                        e.preventDefault();
                        handleAddManualRoot();
                      }
                    }}
                  />
                  <Button variant="subtle" onclick={handleAddManualRoot}>
                    {t("settings.btnInclude")}
                  </Button>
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
                          <svg width="10" height="10" viewBox="0 0 10 10" fill="none" aria-hidden="true">
                            <path d="M2 2L8 8M8 2L2 8" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" />
                          </svg>
                        </button>
                      </span>
                    {/each}
                  </div>
                {/if}
              </div>

              <div class="row-item">
                <div>
                  <label class="item-label" for="setting-excluded">{t("settings.excludedLabel")}</label>
                  <div class="item-desc" id="desc-excluded">{t("settings.excludedDesc")}</div>
                </div>
                <input
                  id="setting-excluded"
                  type="text"
                  class="text-input mono narrow-text"
                  bind:value={excludedInput}
                  aria-describedby="desc-excluded"
                />
              </div>

              <div class="row-item stack">
                <div>
                  <label class="item-label" for="setting-dump-folders">{t("settings.dumpFoldersLabel")}</label>
                  <div class="item-desc" id="desc-dump-folders">{t("settings.dumpFoldersDesc")}</div>
                </div>
                <textarea
                  id="setting-dump-folders"
                  class="textarea-input mono"
                  rows="3"
                  bind:value={dumpFoldersInput}
                  aria-describedby="desc-dump-folders"
                ></textarea>
              </div>
            </div>
          </div>

          <div class="section">
            <h2 class="section-title">{t("settings.sectionLimits")}</h2>
            <div class="group">
              <div class="row-item">
                <div>
                  <label class="item-label" for="setting-budget">{t("settings.budgetLabel")}</label>
                  <div class="item-desc" id="desc-budget">{t("settings.budgetDesc")}</div>
                  {#if fieldErrors["setting-budget"]}
                    <div class="field-error" id="err-budget" role="alert">{fieldErrors["setting-budget"]}</div>
                  {/if}
                </div>
                <div class="num-unit">
                  <input id="setting-budget" type="number" required min="5" max="3600" bind:value={draft.budgetSeconds} aria-invalid={Boolean(fieldErrors["setting-budget"])} aria-describedby={fieldErrors["setting-budget"] ? "desc-budget err-budget" : "desc-budget"} />
                  <span class="mono unit">s</span>
                </div>
              </div>

              <div class="row-item">
                <div>
                  <label class="item-label" for="setting-timeout">{t("settings.timeoutLabel")}</label>
                  <div class="item-desc" id="desc-timeout">{t("settings.timeoutDesc")}</div>
                  {#if fieldErrors["setting-timeout"]}
                    <div class="field-error" id="err-timeout" role="alert">{fieldErrors["setting-timeout"]}</div>
                  {/if}
                </div>
                <div class="num-unit">
                  <input id="setting-timeout" type="number" required min="1" max="3600" bind:value={draft.areaTimeoutSeconds} aria-invalid={Boolean(fieldErrors["setting-timeout"])} aria-describedby={fieldErrors["setting-timeout"] ? "desc-timeout err-timeout" : "desc-timeout"} />
                  <span class="mono unit">s</span>
                </div>
              </div>

              <div class="row-item">
                <div>
                  <label class="item-label" for="setting-depth">{t("settings.depthLabel")}</label>
                  <div class="item-desc" id="desc-depth">{t("settings.depthDesc")}</div>
                </div>
                <select id="setting-depth" class="select-input" bind:value={draft.overviewDepth} aria-describedby="desc-depth">
                  <option value={0}>{t("settings.depth0")}</option>
                  <option value={1}>{t("settings.depth1")}</option>
                </select>
              </div>

              <div class="row-item">
                <div>
                  <label class="item-label" for="setting-max-children">{t("settings.maxChildrenLabel")}</label>
                  <div class="item-desc" id="desc-max-children">{t("settings.maxChildrenDesc")}</div>
                  {#if fieldErrors["setting-max-children"]}
                    <div class="field-error" id="err-max-children" role="alert">{fieldErrors["setting-max-children"]}</div>
                  {/if}
                </div>
                <div class="num-unit">
                  <input id="setting-max-children" type="number" required min="10" max="2000" bind:value={draft.maxChildren} aria-invalid={Boolean(fieldErrors["setting-max-children"])} aria-describedby={fieldErrors["setting-max-children"] ? "desc-max-children err-max-children" : "desc-max-children"} />
                </div>
              </div>

              <div class="row-item">
                <div>
                  <label class="item-label" for="setting-min-display">{t("settings.minDisplayLabel")}</label>
                  <div class="item-desc" id="desc-min-display">{t("settings.minDisplayDesc")}</div>
                  {#if fieldErrors["setting-min-display"]}
                    <div class="field-error" id="err-min-display" role="alert">{fieldErrors["setting-min-display"]}</div>
                  {/if}
                </div>
                <div class="num-unit">
                  <input id="setting-min-display" type="number" required min="0" max="1048576" bind:value={draft.minDisplayMiB} aria-invalid={Boolean(fieldErrors["setting-min-display"])} aria-describedby={fieldErrors["setting-min-display"] ? "desc-min-display err-min-display" : "desc-min-display"} />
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
                  <label class="item-label" for="setting-large-mib">{t("settings.largeFileLabel")}</label>
                  <div class="item-desc" id="desc-large-mib">{t("settings.largeFileDesc")}</div>
                  {#if fieldErrors["setting-large-mib"]}
                    <div class="field-error" id="err-large-mib" role="alert">{fieldErrors["setting-large-mib"]}</div>
                  {/if}
                </div>
                <div class="num-unit">
                  <input id="setting-large-mib" type="number" required min="1" max="1048576" bind:value={draft.largeFileMiB} aria-invalid={Boolean(fieldErrors["setting-large-mib"])} aria-describedby={fieldErrors["setting-large-mib"] ? "desc-large-mib err-large-mib" : "desc-large-mib"} />
                  <span class="mono unit">MiB</span>
                </div>
              </div>

              <label class="row-item">
                <div>
                  <div class="item-label">{t("settings.includeLargeLabel")}</div>
                  <div class="item-desc" id="desc-include-large">{t("settings.includeLargeDesc")}</div>
                </div>
                <Checkbox bind:checked={draft.includeLargeFilesByDefault} ariaLabel={t("settings.includeLargeLabel")} ariaDescribedBy="desc-include-large" />
              </label>

              <div class="row-item">
                <div>
                  <label class="item-label" for="setting-dump-min-size">{t("settings.dumpMinSizeLabel")}</label>
                  <div class="item-desc" id="desc-dump-min-size">{t("settings.dumpMinSizeDesc")}</div>
                  {#if fieldErrors["setting-dump-min-size"]}
                    <div class="field-error" id="err-dump-min-size" role="alert">{fieldErrors["setting-dump-min-size"]}</div>
                  {/if}
                </div>
                <div class="num-unit">
                  <input id="setting-dump-min-size" type="number" required min="0" max="1048576" bind:value={draft.dumpMinSizeMB} aria-invalid={Boolean(fieldErrors["setting-dump-min-size"])} aria-describedby={fieldErrors["setting-dump-min-size"] ? "desc-dump-min-size err-dump-min-size" : "desc-dump-min-size"} />
                  <span class="mono unit">MB</span>
                </div>
              </div>

              <div class="row-item">
                <div>
                  <label class="item-label" for="setting-dump-min-age">{t("settings.dumpMinAgeLabel")}</label>
                  <div class="item-desc" id="desc-dump-min-age">{t("settings.dumpMinAgeDesc")}</div>
                  {#if fieldErrors["setting-dump-min-age"]}
                    <div class="field-error" id="err-dump-min-age" role="alert">{fieldErrors["setting-dump-min-age"]}</div>
                  {/if}
                </div>
                <div class="num-unit">
                  <input id="setting-dump-min-age" type="number" required min="0" max="36500" bind:value={draft.dumpMinAgeDays} aria-invalid={Boolean(fieldErrors["setting-dump-min-age"])} aria-describedby={fieldErrors["setting-dump-min-age"] ? "desc-dump-min-age err-dump-min-age" : "desc-dump-min-age"} />
                  <span class="mono unit">{t("settings.unitDays")}</span>
                </div>
              </div>

              <label class="row-item">
                <div>
                  <div class="item-label">{t("settings.appDetectionLabel")}</div>
                  <div class="item-desc" id="desc-app-det">{t("settings.appDetectionDesc")}</div>
                </div>
                <Checkbox bind:checked={draft.appDetection} ariaLabel={t("settings.appDetectionLabel")} ariaDescribedBy="desc-app-det" />
              </label>
            </div>
          </div>
        {/if}
      </div>
    </div>

    <footer class="settings-footer">
      <div class="footer-left">
        {#if confirmReset}
          <span class="dirty-indicator">{t("settings.resetConfirmTitle")}</span>
          <Button
            bind:element={cancelResetBtnEl}
            variant="subtle"
            disabled={saving}
            onclick={handleCancelReset}
          >
            {t("quarantine.btnCancel")}
          </Button>
          <Button variant="danger" disabled={saving} onclick={handleConfirmReset}>
            {t("settings.btnConfirmReset")}
          </Button>
        {:else}
          <Button
            bind:element={resetTriggerBtnEl}
            variant="subtle"
            disabled={saving}
            onclick={() => (confirmReset = true)}
          >
            {t("settings.btnReset")}
          </Button>
          {#if isDirty}
            <span class="dirty-indicator">{t("settings.dirtyPending")}</span>
          {/if}
        {/if}
      </div>
      <div class="footer-right">
        {#if isDirty}
          <Button variant="secondary" disabled={saving} onclick={discardChanges}>
            {t("settings.btnDiscard")}
          </Button>
        {/if}
        {#if hasScanned && onSaveAndRescan}
          <Button variant="secondary" disabled={saving} onclick={handleSaveRescanClick}>
            {t("settings.btnSaveRescan")}
          </Button>
        {/if}
        <Button type="submit" class="save-cta" variant="primary" disabled={saving}>
          {saving ? t("settings.btnSaving") : t("settings.btnSave")}
        </Button>
      </div>
    </footer>
  </form>
</section>

<style>
  .settings-shell {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    background: var(--color-surface);
  }

  .settings-form {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }

  .settings-scroll {
    flex: 1;
    overflow-y: auto;
    padding: 20px 24px 28px;
  }

  .settings-inner {
    max-width: 780px;
    margin: 0 auto;
    display: flex;
    flex-direction: column;
    gap: 18px;
  }

  .settings-header {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 16px;
    flex-wrap: wrap;
  }

  .page-sub {
    margin: 3px 0 0;
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
  }

  .field-error {
    margin-top: 3px;
    font-size: var(--text-xs);
    color: var(--color-danger-text);
  }

  .settings-tabs {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    padding: 3px;
    border-radius: var(--radius-md);
    background: var(--color-bg);
    border: 1px solid var(--color-border);
    flex-shrink: 0;
  }

  .settings-tab {
    border: 0;
    background: transparent;
    color: var(--color-text-secondary);
    font-family: var(--font-ui);
    font-size: var(--text-xs);
    font-weight: var(--font-weight-medium);
    height: 24px;
    padding: 0 12px;
    border-radius: var(--radius-sm);
    cursor: pointer;
    transition:
      background-color var(--motion-state),
      color var(--motion-state);
  }

  .settings-tab:hover:not(.is-active) {
    color: var(--color-text);
  }

  .settings-tab.is-active {
    background: var(--color-primary-soft);
    color: var(--color-primary-text);
    font-weight: var(--font-weight-semibold);
  }

  .section {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .section-title {
    margin: 0;
    font-size: var(--text-xs);
    font-weight: var(--font-weight-semibold);
    letter-spacing: var(--tracking-caps);
    text-transform: uppercase;
    color: var(--color-text-tertiary);
  }

  .group {
    background: var(--color-bg);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    overflow: hidden;
  }

  .row-item {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    padding: 10px 14px;
    border-bottom: 1px solid var(--color-border);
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
    display: block;
    font-size: var(--text-sm);
    font-weight: var(--font-weight-medium);
    color: var(--color-text);
  }

  .item-desc {
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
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
    font-size: var(--text-xs);
    padding: 5px 8px;
    border-radius: var(--radius-md);
    border: 1px solid var(--color-border-strong);
    background: var(--color-surface);
    color: var(--color-text);
  }

  .text-input::placeholder {
    color: var(--color-text-tertiary);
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
    font-size: var(--text-xs);
    color: var(--color-text-secondary);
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
    padding: 2px 4px 2px 8px;
    border-radius: var(--radius-sm);
    background: var(--color-surface);
    border: 1px solid var(--color-border);
    font-size: var(--text-xs);
    color: var(--color-text);
  }

  .chip-remove {
    border: 0;
    background: transparent;
    color: var(--color-text-secondary);
    cursor: pointer;
    width: 24px;
    height: 24px;
    border-radius: var(--radius-sm);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    padding: 0;
  }

  .chip-remove:hover {
    color: var(--color-danger-text);
    background: var(--color-subtle);
  }

  .settings-footer {
    min-height: 54px;
    padding: 10px 24px;
    border-top: 1px solid var(--color-border);
    background: var(--color-bg);
    display: flex;
    justify-content: space-between;
    align-items: center;
    flex-wrap: wrap;
    gap: 10px 12px;
    flex-shrink: 0;
  }

  .footer-left,
  .footer-right {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px 10px;
  }

  .footer-right :global(.save-cta) {
    min-width: 112px;
  }

  .dirty-indicator {
    font-size: var(--text-xs);
    font-weight: var(--font-weight-medium);
    color: var(--color-warn);
  }

  @media (prefers-reduced-motion: reduce) {
    .settings-tab {
      transition: none;
    }
  }
</style>
