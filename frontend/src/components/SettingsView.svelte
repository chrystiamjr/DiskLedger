<script lang="ts">
  import { untrack } from "svelte";
  import { shortenHomePath } from "../lib/format";
  import type { Settings } from "../lib/types";

  interface Props {
    settings: Settings;
    homeDir: string;
    saving: boolean;
    errorMessage: string | null;
    onSave: (next: Settings) => void;
    onReset: () => void;
    onSelectDirectory: () => Promise<string>;
  }

  let {
    settings,
    homeDir,
    saving,
    errorMessage,
    onSave,
    onReset,
    onSelectDirectory
  }: Props = $props();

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
        <h1 class="page-title">Configurações de Varredura</h1>
        <p class="page-sub">
          Salvas em <span class="mono">~/.config/diskledger/settings.json</span>. As travas de
          segurança de quarentena continuam sempre ativas.
        </p>
      </div>
    </div>

    {#if errorMessage}
      <div class="error-banner" role="alert">{errorMessage}</div>
    {/if}

    <div class="section">
      <h2 class="section-title">O que pesquisar</h2>
      <div class="group">
        <label class="row-item">
          <div>
            <div class="item-label">Docker Desktop</div>
            <div class="item-desc mono">~/Library/Containers/com.docker.docker · modo guiado</div>
          </div>
          <input type="checkbox" bind:checked={draft.presets.docker} />
        </label>

        <label class="row-item">
          <div>
            <div class="item-label">Simuladores Xcode</div>
            <div class="item-desc">CoreSimulator do usuário e do sistema · modo guiado</div>
          </div>
          <input type="checkbox" bind:checked={draft.presets.simulators} />
        </label>

        <label class="row-item">
          <div>
            <div class="item-label">Aplicativos</div>
            <div class="item-desc mono">/Applications · modo guiado</div>
          </div>
          <input type="checkbox" bind:checked={draft.presets.applications} />
        </label>

        <label class="row-item">
          <div>
            <div class="item-label">Caches de build e pacotes</div>
            <div class="item-desc">Gradle, npm, Yarn, nvm e pub-cache</div>
          </div>
          <input type="checkbox" bind:checked={draft.presets.buildCaches} />
        </label>

        <label class="row-item">
          <div>
            <div class="item-label">Caches do usuário e ferramentas locais</div>
            <div class="item-desc mono">~/.cache · ~/Library/Caches · ~/.local</div>
          </div>
          <input type="checkbox" bind:checked={draft.presets.userCaches} />
        </label>

        <label class="row-item">
          <div>
            <div class="item-label">Pastas pessoais</div>
            <div class="item-desc mono">~/Downloads · ~/Workspace (raízes protegidas; drill-down para arquivos)</div>
          </div>
          <input type="checkbox" bind:checked={draft.presets.personalFolders} />
        </label>

        <label class="row-item">
          <div>
            <div class="item-label">Incluir dumps .hprof na varredura principal</div>
            <div class="item-desc">Preenche automaticamente a aba Dumps .hprof ao clicar em Iniciar Varredura</div>
          </div>
          <input type="checkbox" bind:checked={draft.presets.hprofDumps} />
        </label>
      </div>
    </div>

    <div class="section">
      <h2 class="section-title">Onde pesquisar e exclusões</h2>
      <div class="group">
        <div class="row-item stack">
          <div class="row-head">
            <div>
              <div class="item-label">Pastas extras na Visão Geral</div>
              <div class="item-desc">
                Adicione diretórios fora dos presets padrão (ex.: <span class="mono">~/Movies</span>).
              </div>
            </div>
            <button type="button" class="btn" onclick={handlePickFolder}>
              Adicionar pasta…
            </button>
          </div>

          <div class="manual-row">
            <input
              type="text"
              class="text-input mono"
              placeholder="~/Movies ou /caminho/da/pasta"
              bind:value={customRootInput}
              onkeydown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  handleAddManualRoot();
                }
              }}
            />
            <button type="button" class="btn btn-subtle" onclick={handleAddManualRoot}>
              Incluir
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
                    aria-label={`Remover ${root}`}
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
            <div class="item-label">Padrões excluídos</div>
            <div class="item-desc">Aplicados na busca de dumps .hprof e arquivos grandes recursivos (separados por vírgula)</div>
          </div>
          <input
            type="text"
            class="text-input mono narrow-text"
            bind:value={excludedInput}
            aria-label="Padrões excluídos"
          />
        </div>

        <div class="row-item stack">
          <div>
            <div class="item-label">Pastas de busca para dumps .hprof</div>
            <div class="item-desc">Uma pasta por linha (aceita <span class="mono">~/</span> e <span class="mono">$HOME</span>)</div>
          </div>
          <textarea
            class="textarea-input mono"
            rows="3"
            bind:value={dumpFoldersInput}
            aria-label="Pastas de busca para dumps .hprof"
          ></textarea>
        </div>
      </div>
    </div>

    <div class="section">
      <h2 class="section-title">Limites de varredura e profundidade</h2>
      <div class="group">
        <div class="row-item">
          <div>
            <div class="item-label">Orçamento total da varredura</div>
            <div class="item-desc">Tempo máximo antes de marcar áreas restantes como timeout (5–3600s)</div>
          </div>
          <div class="num-unit">
            <input type="number" required min="5" max="3600" bind:value={draft.budgetSeconds} />
            <span class="mono unit">s</span>
          </div>
        </div>

        <div class="row-item">
          <div>
            <div class="item-label">Timeout por área individual</div>
            <div class="item-desc">Evita que uma pasta lenta bloqueie as demais (1–3600s)</div>
          </div>
          <div class="num-unit">
            <input type="number" required min="1" max="3600" bind:value={draft.areaTimeoutSeconds} />
            <span class="mono unit">s</span>
          </div>
        </div>

        <div class="row-item">
          <div>
            <div class="item-label">Profundidade na Visão Geral</div>
            <div class="item-desc">0 mede apenas a raiz de cada área; 1 lista filhos imediatos já na primeira passada</div>
          </div>
          <select class="select-input" bind:value={draft.overviewDepth}>
            <option value={0}>0 — Raízes (mais rápido)</option>
            <option value={1}>1 — Filhos imediatos</option>
          </select>
        </div>

        <div class="row-item">
          <div>
            <div class="item-label">Máximo de filhos por pasta</div>
            <div class="item-desc">Limite de entradas inspecionadas ao explorar uma pasta (10–2000)</div>
          </div>
          <div class="num-unit">
            <input type="number" required min="10" max="2000" bind:value={draft.maxChildren} />
          </div>
        </div>

        <div class="row-item">
          <div>
            <div class="item-label">Tamanho mínimo para exibir na lista</div>
            <div class="item-desc">0 MiB exibe tudo; valores maiores ocultam itens pequenos da lista</div>
          </div>
          <div class="num-unit">
            <input type="number" required min="0" max="1048576" bind:value={draft.minDisplayMiB} />
            <span class="mono unit">MiB</span>
          </div>
        </div>
      </div>
    </div>

    <div class="section">
      <h2 class="section-title">Arquivos grandes e Dumps .hprof</h2>
      <div class="group">
        <div class="row-item">
          <div>
            <div class="item-label">Considerar “arquivo grande” a partir de</div>
            <div class="item-desc">Threshold padrão usado na busca recursiva de arquivos grandes</div>
          </div>
          <div class="num-unit">
            <input type="number" required min="1" max="1048576" bind:value={draft.largeFileMiB} />
            <span class="mono unit">MiB</span>
          </div>
        </div>

        <label class="row-item">
          <div>
            <div class="item-label">Buscar arquivos grandes por padrão ao abrir pastas</div>
            <div class="item-desc">Ativa automaticamente o filtro de arquivos grandes no drill-down</div>
          </div>
          <input type="checkbox" bind:checked={draft.includeLargeFilesByDefault} />
        </label>

        <div class="row-item">
          <div>
            <div class="item-label">Tamanho mínimo de dump .hprof</div>
            <div class="item-desc">Arquivos .hprof menores que este valor são ignorados</div>
          </div>
          <div class="num-unit">
            <input type="number" required min="0" max="1048576" bind:value={draft.dumpMinSizeMB} />
            <span class="mono unit">MB</span>
          </div>
        </div>

        <div class="row-item">
          <div>
            <div class="item-label">Idade mínima de dump .hprof</div>
            <div class="item-desc">0 inclui dumps recentes; padrão 7 dias</div>
          </div>
          <div class="num-unit">
            <input type="number" required min="0" max="36500" bind:value={draft.dumpMinAgeDays} />
            <span class="mono unit">dias</span>
          </div>
        </div>

        <label class="row-item">
          <div>
            <div class="item-label">Detectar aplicativo de origem (.hprof)</div>
            <div class="item-desc">Identifica Android Studio, IntelliJ, Gradle, Eclipse, etc.</div>
          </div>
          <input type="checkbox" bind:checked={draft.appDetection} />
        </label>
      </div>
    </div>

    <footer class="settings-footer">
      <button type="button" class="btn" disabled={saving} onclick={onReset}>
        Restaurar padrões
      </button>
      <button type="submit" class="btn btn-primary" disabled={saving}>
        {saving ? "Salvando…" : "Salvar configurações"}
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
