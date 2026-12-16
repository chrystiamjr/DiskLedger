# DiskLedger v1.1 — Tela Inicial (Start Scan), Progresso e Configurações

**Data:** 2026-12-15  
**Branch:** `feat/go-wails-gui`  
**Status:** Implementado (aprovado no Plannotator; nome adotado: **DiskLedger**, progresso circular SVG, execução **Native** + revisão independente)

---

## 1. Objetivo

Evoluir a experiência da GUI em Go + Wails v2 em três frentes solicitadas após uso real no macOS:

1. **Sem auto-scan ao abrir:** o app abre em uma **tela inicial limpa** com botão central **Iniciar Varredura** (inspirado no fluxo de foco único do Driver Booster, porém mantendo 100% a estética sóbria nativa do macOS — anel azul Apple `#0071E3`, zero neon/vermelho gamer).
2. **Progresso visual dedicado durante a busca unificada:** ao clicar em **Iniciar Varredura**, o app executa em uma passada as áreas selecionadas + dumps `.hprof`, exibindo anel de progresso (`%`), fase atual, caminho sendo medido ao vivo e botão **Parar**. Só ao finalizar (ou ao parar com parciais) apresenta as abas **Visão Geral** e **Dumps `.hprof`** preenchidas.
3. **Aba `Configurações` persistida em disco (`~/.config/diskledger/settings.json`):** permite escolher **o que** pesquisar (presets por categoria), **onde** pesquisar (pastas extras com seletor nativo macOS + exclusões), **limites** (orçamento, timeout, profundidade, tamanho mínimo exibido) e **o que considerar "arquivo grande"** (threshold em MiB + padrão no drill-down).
4. **Polimento de breadcrumbs:** exibir apenas o nome de cada pasta no breadcrumb do drill-down (`Visão Geral / com.docker.docker / Data / vms / 0 / data`) com caminho completo no tooltip, evitando quebra em duas linhas.

---

## 2. Garantias de Segurança (Inalteradas)

- `internal/policy` continua sendo a única autoridade de elegibilidade. Mesmo que o usuário adicione uma pasta protegida em **Pastas extras**, ela é apenas medida em modo `readonly`/`guided` — nunca se torna elegível para quarentena.
- Todos os testes automatizados continuam isolados em `t.TempDir()`.
- O arquivo `~/.config/diskledger/settings.json` é gravado atomicamente (temp file + `fsync` + `os.Rename`), preservando fallback de leitura do `config.conf` legado (`~/.config/heap-sweeper/config.conf`) caso `settings.json` ainda não exista.

---

## 3. Arquitetura e Mudanças por Tarefa (4 Tasks TDD)

### Task A — Modelo e Persistência de Configurações (`internal/config/settings.go`)
- **Arquivos:** `internal/config/settings.go`, `internal/config/settings_test.go`
- **Estrutura `config.Settings` (JSON `camelCase`):**
  - `Presets`: `docker`, `simulators`, `applications`, `buildCaches`, `userCaches`, `personalFolders`, `hprofDumps` (todos `true` por padrão)
  - `CustomRoots []string`: pastas adicionais para a Visão Geral
  - `DumpScanFolders []string`: pastas de busca para `.hprof` (padrão `$HOME`, `/tmp`, `/var/tmp`)
  - `ExcludedPatterns []string`: padrões ignorados (padrão `node_modules`, `.git`)
  - `BudgetSeconds int` (padrão `30`, range `5..3600`)
  - `AreaTimeoutSeconds int` (padrão `15`, range `1..3600`)
  - `OverviewDepth int` (`0` = medir raiz da área, `1` = incluir filhos imediatos; padrão `0`)
  - `MaxChildren int` (padrão `200`, range `10..2000`)
  - `MinDisplayMiB int` (ocultar itens abaixo deste limite na lista; padrão `0` = mostrar todos)
  - `LargeFileMiB int` (definição de "arquivo grande"; padrão `100`, range `1..1048576`)
  - `IncludeLargeFilesByDefault bool` (padrão `false`)
  - `DumpMinSizeMB int` (padrão `10`), `DumpMinAgeDays int` (padrão `7`), `AppDetection bool` (padrão `true`)
- **Funções:** `DefaultSettings(homeDir)`, `ValidateSettings(s)`, `LoadSettings(settingsPath, legacyConfigPath, homeDir)`, `SaveSettings(settingsPath, s)`.
- **Testes TDD:** defaults, fallback de `config.conf`, round-trip `SaveSettings` → `LoadSettings`, validação de limites inválidos.

### Task B — Varredura Unificada, Profundidade e Ponte Wails (`internal/scanner`, `internal/bridge`)
- **Arquivos:** `internal/scanner/types.go`, `internal/scanner/scanner.go`, `internal/scanner/scanner_test.go`, `internal/bridge/app.go`, `internal/bridge/app_test.go`
- **Scanner:**
  - `RootsForSettings(homeDir string, s config.Settings) []string` — monta a lista deduplicada de raízes ativas a partir dos toggles de `Presets` + `CustomRoots`.
  - Suporte a `OverviewDepth` (`0` ou `1`) e `ExcludedPatterns` respeitados em `Overview` / `InspectRoot`.
  - `ProgressEvent` ganha `Phase string` (`"overview" | "dumps" | "inspect" | "retry"`) e `Percent int` (`0..100`).
  - `Observation` ganha `Source string` (`"overview" | "dumps" | "inspect" | "retry"`) para o frontend separar os resultados da varredura unificada sem ambiguidade.
- **Bridge Wails (`internal/bridge/app.go`):**
  - `GetSettings() (config.Settings, error)`
  - `SaveSettings(s config.Settings) (config.Settings, error)`
  - `ResetSettings() (config.Settings, error)`
  - `SelectDirectory(title string) (string, error)` — abre o seletor nativo de pasta do macOS (`wailsruntime.OpenDirectoryDialog`), injetável para testes.
  - `StartFullScan() error` — carrega `Settings` atual, roda Fase 1 (`Overview` com progresso `0..80%` se `hprofDumps` ativo, ou `0..100%`) e Fase 2 (`ScanDumps` com progresso `80..100%`), emitindo `scan:progress`, `scan:observation` (com `source: "overview"` ou `"dumps"`) e `scan:done` (`mode: "full"`).
- **Testes TDD:** `RootsForSettings`, `StartFullScan` emitindo fases `overview` + `dumps` + cancelamento preservando parciais, `GetSettings`/`SaveSettings`/`ResetSettings`.

### Task C — UI de Tela Inicial, Progresso e Breadcrumbs Compactos (`frontend/`)
- **Arquivos:** `frontend/src/components/ScanHub.svelte` (novo), `frontend/src/components/Topbar.svelte`, `frontend/src/components/AreaList.svelte`, `frontend/src/App.svelte`, `frontend/src/lib/types.ts`, `frontend/src/lib/format.ts`, `frontend/src/lib/format.test.ts`
- **Comportamento:**
  - Ao abrir o app: carrega apenas `GetVolumeInfo()`, `ListQuarantine()` e `GetSettings()`. **Não dispara varredura automática.**
  - `ScanHub.svelte` exibe:
    - **Idle:** anel sóbrio com botão central **Iniciar Varredura**, resumo do volume (`32,8 GiB livres`), resumo do escopo configurado e atalho **Configurações**.
    - **Scanning:** anel SVG animado com `%` real, título da fase (`Verificando áreas (9/14)` / `Buscando dumps .hprof`), caminho atual em monospace, tempo decorrido, contador de itens encontrados e botão **Parar**.
  - Ao receber `scan:done` (completo ou interrompido com resultados parciais): exibe automaticamente os resultados na lista + inspetor (e a aba `Dumps .hprof` já populada).
  - `AreaList.svelte`: filtra visualmente itens abaixo de `settings.minDisplayMiB` (com contador discreto "N itens abaixo de X MiB ocultos" e opção de mostrar) e usa **breadcrumbs curtos** (`basename` de cada segmento com caminho completo no `title`).

### Task D — Aba `Configurações`, Rebuild `.app` e Verificação Integrada
- **Arquivos:** `frontend/src/components/SettingsView.svelte` (novo), `frontend/src/App.svelte`, `frontend/src/components/Topbar.svelte`, `README.md`
- **Comportamento:**
  - Nova aba **Configurações** no segmented control da Topbar (`Visão Geral` | `Dumps .hprof` | `Quarentena` | `Configurações`).
  - Seções limpas com divisores 1px: **O que pesquisar** (7 toggles), **Onde pesquisar** (pastas extras + botão `Adicionar pasta…` nativo + exclusões), **Limites da varredura** (orçamento, timeout, profundidade `0`/`1`, limite mínimo de exibição), **Arquivos grandes e Dumps `.hprof`** (threshold de arquivo grande em MiB, toggle padrão no drill-down, tamanho/idade mínima de `.hprof`).
  - Botões **Salvar alterações** e **Restaurar padrões**, com feedback claro se a configuração mudou desde a última varredura (*"Configurações atualizadas — clique em Nova Varredura para aplicar"*).
- **Verificação final:** `go vet ./...`, `go test -race -count=1 ./...`, `pnpm test -- --run`, `pnpm check`, `pnpm build`, `wails build -m -nosyncgomod -s -clean` e captura de print atualizado.

---

## 4. Decisões Aprovadas

- **Modo de execução:** `Native` (4 tarefas implementadas em sequência + revisão independente ao final).
- **Indicador de progresso:** Anel circular SVG com `%` real, fase ativa, caminho em monospace e botão **Parar**.
- **Identidade:** App renomeado para **DiskLedger** (`~/.config/diskledger/settings.json`, `~/.local/state/diskledger/`, `DiskLedger.app`), preservando leitura de fallback e proteção de quarentena para o legado `heap-sweeper`.
