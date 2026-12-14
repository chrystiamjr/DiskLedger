# heap-sweeper GUI (Go + Wails) — Design e Plano Arquitetural

**Data:** 2026-12-14  
**Status:** Aprovado pelo usuário (2026-12-14) — migrando 100% do projeto para Go + Wails na raiz do repositório  
**Escopo inicial:** macOS (arquitetura portátil em Go; legado Bash será removido após port completo)

---

## 1. Problema e Intenção

Hoje, `./bin/heap-sweeper --diagnose` despeja cinco linhas truncadas no terminal (`com.dock...`, `CoreSimul...`), esconde o restante atrás de `--json`, interrompe áreas pesadas (`~/Workspace`, `~/Library/Caches`) sem oferecer retomada interativa e obriga o usuário a copiar comandos longos para dar drill-down.

O objetivo da v1 da GUI é transformar o `heap-sweeper` em um **utilitário desktop sóbrio para macOS** (Go + Wails) que:

1. Mostra **todas** as áreas monitoradas em tempo real conforme terminam, com barras proporcionais legíveis e drill-down com um clique.
2. Permite **retomar** áreas que atingiram timeout ou aprofundar qualquer pasta sem voltar ao terminal.
3. Oferece **limpeza segura em dois estágios com ponto de retorno** — primeiro uma **quarentena reversível** (1 clique para restaurar), depois uma **liberação definitiva explícita** para realmente recuperar espaço em disco no macOS.
4. Mantém o rigor técnico já construído em `lib/diagnose.sh`: nunca promete ganho garantido em APFS, nunca soma linhas sobrepostas e nunca toca em áreas de alto risco (Docker, Xcode Simulators, `.git`, `/System`).

---

## 2. Escopo: Objetivos, Não-Objetivos e Anti-Objetivos

### Objetivos (v1)
- **Visão Geral progressiva:** mede as 16 áreas padrão do macOS com streaming por área, exibindo espaço disponível do volume (`df` / `statfs`), cobertura (`14/16`) e botão para **Cancelar** (preservando o que já foi medido) ou **Retomar** áreas incompletas.
- **Exploração e Drill-down:** clicar em qualquer pasta lista filhos ordenados por espaço alocado + arquivos grandes (`>= 100 MiB`, ajustável), com breadcrumbs e botão **Abrir no Finder**.
- **Visão de Dumps `.hprof`:** traz o fluxo original do `heap-sweeper` (detecção de app JetBrains, Android Studio, Gradle, Eclipse, etc. + filtro por idade) para a mesma janela.
- **Limpeza em 2 estágios (Quarentena + Liberação real):**
  - **Estágio 1 — Quarentena reversível:** move itens elegíveis para quarentena no mesmo volume APFS (operação instantânea, sem cópia), gravando manifesto com caminho original, tamanho, data e lote. Restaurar devolve o arquivo ao caminho exato. A UI mostra claramente: *"Na quarentena: X GiB (ainda ocupando disco — reversível)"*.
  - **Estágio 2 — Liberar espaço real:** exclui permanentemente **apenas** itens da quarentena do `heap-sweeper`, mediante confirmação explícita, registrando tudo no audit log (`~/.local/state/heap-sweeper/cleanup-YYYY-MM-DD.log`).
- **Ações guiadas para ferramentas externas:** para Docker (`com.docker.docker`), Xcode Simulators (`CoreSimulator`), Backups e `/Applications`, o app bloqueia remoção direta e oferece **Abrir app / Finder** ou **Copiar comando seguro**.
- **Visual nativo sóbrio (anti-AI-slop):** cara de utilitário macOS (Activity Monitor / Finder), zero neon, zero gradientes decorativos, zero cards SaaS genéricos. Veja o protótipo clicável na aba seguinte do Plannotator (`heap-sweeper-gui-mockup.html`).

### Não-Objetivos (v1)
- Executar `docker system prune`, `xcrun simctl delete` ou comandos destrutivos de terceiros dentro do app.
- Suporte completo a Linux/Windows na v1 (mantemos separação de código para portar depois).
- Busca de arquivos duplicados por conteúdo, agendador em menu-bar ou monitoramento contínuo.
- Manter paralelamente o CLI legado em Bash/Bats após o port para Go (o histórico Git preserva a v1 em Bash; o repositório passa a ser 100% Go + Wails).

### Anti-Objetivos (falha mesmo se "funcionar")
- Prometer "X GiB livres garantidos" ignorando clones, snapshots ou hard links do APFS.
- Apagar arquivos permanentemente sem passar pela quarentena reversível ou sem confirmação explícita.
- Travar a interface durante varreduras ou descartar resultados parciais ao cancelar.
- Visual com cara de template de IA (neon, sombras pesadas, animações gratuitas, excesso de badges).

---

## 3. Abordagens e Decisões Arquiteturais (Confirmadas)

Todas as 4 decisões foram respondidas no Plannotator:

1. **Motor de varredura e migração total — 100% Go nativo (`internal/scanner` + `internal/classify`) na raiz do repositório, aposentando o legado Bash/Bats ao final do port.**
   - *Alternativa descartada:* envolver `./bin/heap-sweeper --diagnose --json` via `os/exec` ou manter duas bases (Bash + Go) em paralelo.
   - *Por quê:* streaming em tempo real por área via Wails Events, cancelamento imediato via `context.Context`, velocidade nativa em `~/Workspace` e `~/Library/Caches`, cobertura completa em `go test` e zero duplicação de manutenção.
2. **Ponto de retorno (Quarentena) — Quarentena dedicada do `heap-sweeper` (`~/.local/state/heap-sweeper/quarantine/<batch-id>/`) + manifesto JSONL.**
   - *Alternativa descartada:* mover para `~/.Trash` do macOS + manifesto paralelo (risco de conflito de nomes, dessincronização ao esvaziar pelo Finder e restrições de permissão TCC).
   - *Por quê:* `os.Rename` atômico e instantâneo no mesmo volume APFS (zero cópia), restauração 1-clique confiável e esvaziamento isolado apenas dos itens do app sem tocar na Lixeira pessoal.
3. **Frontend no Wails v2 — Wails v2 + Svelte + TypeScript + CSS puro com tokens.**
   - *Alternativas descartadas:* React + TypeScript (mais boilerplate) e Vanilla TypeScript (gestão manual de seleção múltipla, breadcrumbs e quarentena).
   - *Por quê:* Wails v2 estável, bundle pequeno, reatividade direta para listas em streaming e zero UI kit genérico.
4. **Elegibilidade para Quarentena — Artefatos técnicos/caches, `.hprof` e arquivos individuais após drill-down (inclusive `~/Downloads`), bloqueando pastas inteiras pessoais (`~/Documents`, etc.) e qualquer pasta contendo `.git`.**
   - *Alternativa descartada:* restringir apenas a caches técnicos e `.hprof` (impediria limpar arquivos grandes óbvios em `~/Downloads`).
   - *Por quê:* cobre o uso real de liberação de espaço mantendo trava rígida no backend contra mover pastas pessoais inteiras ou repositórios Git.

---

## 4. Arquitetura (Módulos Profundos e Limites de Segurança)

O projeto passa a ser **100% Go + Wails na raiz do repositório**. Os arquivos Bash (`bin/`, `lib/`, `tests/`, `install.sh`, `uninstall.sh`, `share/`) permanecem como referência somente durante o port das regras (Fases 1–3) e são removidos na Fase 4, junto com a atualização do CI para Go + Svelte.

```text
heap-sweeper/
├── go.mod
├── wails.json
├── main.go
├── internal/
│   ├── config/        # Leitura compatível de ~/.config/heap-sweeper/config.conf
│   ├── policy/        # Trava inviolável de segurança (blocklist + elegibilidade)
│   ├── classify/      # Port fiel de lib/diagnose.sh + lib/detect.sh (.hprof)
│   ├── scanner/       # Varredura concorrente com context, stat blocks, dedup hard links
│   ├── quarantine/    # Stage (rename), Restore, Purge seletivo, manifesto JSONL, audit log
│   └── bridge/        # API fina exposta ao frontend Wails + emissão de eventos
├── frontend/          # UI sóbria Svelte + TS (tokens CSS + 3 visões)
└── docs/              # Specs, planos e pesquisa preservados
```

### Contratos críticos de segurança (enforced no backend Go)
1. **`internal/policy` é a única autoridade de elegibilidade:** a UI nunca decide sozinha o que pode ser movido ou apagado. Antes de qualquer `Stage` ou `Purge`, o backend valida:
   - Caminho canônico resolvido (rejeita symlinks, `..`, raízes de volume e `/` ou `$HOME`).
   - **Bloqueio absoluto (nunca elegíveis para quarentena):** `/System`, `/private/var/vm`, `/Library`, `/Applications`, `*/.git` (e filhos), `*/com.docker.docker*`, `*/Docker.raw`, `*.qcow2`, `*/CoreSimulator*`, `*/Backups*`, `*.backupbundle`, `*.sparsebundle`.
   - **Proteção de diretórios e descendentes:** diretórios raiz de nível superior (`$HOME`, `~/Workspace`, `~/Downloads`, `~/Documents`, `~/Library/Caches` inteira) não podem ser movidos em bloco — apenas subdiretórios específicos de cache/build (ex.: `modules-2`, `node_modules`) ou arquivos individuais após drill-down. Antes de mover qualquer diretório, `policy` verifica se ele contém `.git` ou marcador protegido; se contiver, bloqueia.
   - **Ações guiadas (somente leitura no app):** Docker, CoreSimulator, Backups e `/Applications` retornam `ActionMode: "guided"` com **comando somente leitura de inspeção** (`docker system df`, `xcrun simctl runtime list`, `xcrun simctl list devices unavailable`) e atalho `RevealInFinder` — nunca copia comando destrutivo pronto. `/System`, `/private/var/vm`, `/Library` e `.git` exibem apenas aviso somente leitura (sem comando).
   - **`Purge` restrito:** só aceita IDs presentes no manifesto cujo caminho físico resolvido esteja estritamente dentro de `~/.local/state/heap-sweeper/quarantine/`.
2. **Integridade na restauração (`Restore`):**
   - Verifica se o diretório pai existe (recria se necessário) e **nunca sobrescreve** um arquivo/pasta que já voltou a existir no destino — retorna erro claro oferecendo restaurar com sufixo ou abrir a quarentena no Finder.
   - Se o arquivo estiver em volume diferente da quarentena (`EXDEV`), falha explicitamente sem fazer cópia silenciosa destrutiva.
3. **Distribuição macOS e permissões (TCC):**
   - O `.app` roda **fora do macOS App Sandbox** (build local / distribuição direta), pois o App Sandbox impede varredura de `$HOME` e `rename()` atômico para a quarentena.
   - Erros `EPERM`/`EACCES` do TCC (ex.: `~/Downloads`, `~/Documents`, Docker) são reportados com status próprio `permission_denied` (distinto de `timeout`) e aviso direto para conceder *Acesso Total ao Disco* se desejado — nunca contados como vazios.
4. **Honestidade de métricas (APFS):**
   - Mede blocos alocados (`stat.Blocks * 512`) separados de tamanho lógico (`stat.Size`).
   - Deduplica hard links por `(dev, inode)` no mesmo scan.
   - Nunca exibe "Total recuperável garantido" somando diretórios e arquivos sobrepostos; exibe *"Espaço alocado medido"* na exploração e *"Espaço retido na quarentena"* no staging.
5. **Integração com o CLI existente:**
   - A aba **Dumps `.hprof`** roda **sob demanda** ao ser aberta (não compete com o orçamento da Visão Geral no startup) e lê `~/.config/heap-sweeper/config.conf` em modo somente leitura para herdar `scan_folders`, `min_age_days`, `min_size_mb`, `excluded_patterns` e `app_detection`.
   - O audit log em `~/.local/state/heap-sweeper/cleanup-YYYY-MM-DD.log` mantém o formato append-only com verbos explícitos: `<ISO_TS> STAGE|RESTORE|PURGE <path> <bytes> <category>`.

---

## 5. Direção Visual (Anti-AI-Slop)

Baseada na skill `frontend-design` e demonstrada no protótipo interativo anexo (`heap-sweeper-gui-mockup.html`):

| Token | Claro (macOS) | Escuro (macOS) | Uso |
| :--- | :--- | :--- | :--- |
| Canvas | `#F5F5F7` | `#1C1C1E` | Fundo da janela e barra superior |
| Surface | `#FFFFFF` | `#242426` | Lista principal e painel inspetor |
| Border | `#E5E5EA` | `#38383A` | Divisores 1px (sem sombras decorativas) |
| Texto primário / secundário | `#1D1D1F` / `#6E6E73` | `#F5F5F7` / `#98989D` | Hierarquia clara sem all-caps |
| Accent funcional | `#0071E3` | `#0A84FF` | Seleção ativa, foco e barras proporcionais |
| Aviso / Quarentena | `#B25000` | `#FF9F0A` | Timeout, cobertura parcial e espaço retido |
| Destrutivo | `#D70015` | `#FF453A` | Exclusivo para **Liberar espaço real** |

- **Tipografia:** `-apple-system, BlinkMacSystemFont, "SF Pro Text", sans-serif` na interface; `"SF Mono", ui-monospace` com `tabular-nums` apenas em bytes e caminhos.
- **Estrutura de 3 zonas:**
  1. **Barra superior compacta:** capacidade do volume (`32,8 GiB livres`), progresso/cancelamento do scan e seletor de 3 abas (**Visão Geral**, **Dumps `.hprof`**, **Quarentena**).
  2. **Lista principal (~65%):** todas as áreas/filhos sem truncamento agressivo, barra proporcional discreta, botão **Retomar** em áreas com timeout e drill-down clicável com breadcrumbs.
  3. **Inspetor lateral (~35%):** caminho completo, alocado vs. lógico, aviso APFS e ação contextual única (`Mover para Quarentena` para itens seguros; `Abrir no Finder` / `Copiar comando` para ferramentas externas).

---

## 6. Plano de Implementação (Fases)

Após a sua aprovação deste design, vamos gerar o plano detalhado tarefa a tarefa (`writing-plans`) seguindo estas 4 fases com TDD:

1. **Fase 1 — Política, Classificação e Scanner em Go (`internal/policy`, `internal/classify`, `internal/scanner`)**
   - Portar classificação de `lib/diagnose.sh` e detecção `.hprof` de `lib/detect.sh`.
   - Implementar scanner concorrente com orçamento de tempo, timeout por área, dedup de hard links, proteção contra symlinks/mount points e streaming via channel.
   - Cobertura completa em `go test` com árvores temporárias (arquivos esparsos, hard links, timeouts, cancelamento).
2. **Fase 2 — Quarentena Reversível e Audit Log (`internal/quarantine`)**
   - Implementar `Stage`, `List`, `Restore` (com guarda contra sobrescrita) e `Purge` (restrito ao diretório de quarentena) + manifesto JSONL + compatibilidade com `cleanup-YYYY-MM-DD.log`.
   - Testes de segurança provando que `policy` bloqueia caminhos protegidos e que `Restore` recupera integralmente o conteúdo original.
3. **Fase 3 — App Wails v2 e Interface Visual (`main.go`, `frontend/`)**
   - Instalar `wails` CLI, criar scaffold na raiz, conectar `internal/bridge` com eventos de streaming.
   - Construir as 3 visões (Visão Geral + drill-down/retomar, Dumps `.hprof`, Quarentena + modal de liberação definitiva) fiéis ao protótipo aprovado.
4. **Fase 4 — Verificação Integrada, Remoção do Legado Bash e Documentação**
   - Rodar `go test -race ./...`, testes/typecheck do frontend, build do `.app` macOS e smoke test em pasta de teste controlada.
   - Remover o legado Bash (`bin/`, `lib/`, `tests/`, `install.sh`, `uninstall.sh`, `share/`), atualizar `.github/workflows/ci.yml` para Go + frontend e reescrever o `README.md` para o app Go + Wails.

---

## 7. O que fica a cargo da implementação (defaults propostos)

- **Orçamento padrão na Visão Geral:** 4 workers concorrentes (vs. 2 no Bash), 30s de orçamento padrão e botão **Retomar** com 120s para áreas que estourarem o limite.
- **Formato de unidades:** base binária (`KiB`, `MiB`, `GiB`) consistente com o CLI atual e o print.
- **Persistência da Quarentena:** `~/.local/state/heap-sweeper/quarantine/` (alinhado ao diretório XDG já usado pelos logs do projeto).
- **Retenção:** nenhum auto-purge silencioso na v1 — itens ficam na quarentena até você clicar em **Restaurar** ou **Liberar espaço real**.
