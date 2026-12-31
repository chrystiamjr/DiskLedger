# DiskLedger — Atomic Design System & Component Specs

> **Referência visual no Paper:** [DiskLedger — Design System](https://app.paper.design/file/01MB40EQPTA8QD3NHXPGMHPX6T)
> **Linguagem visual:** *Maritime Instrument* (utilitário nativo macOS, modo *Operate*, Light + Dark com contraste WCAG AA `>= 4.5:1`).
> **Autoridade de segurança:** `internal/policy` é a fonte única de verdade (`reversible`, `guided`, `protected`). Nenhum componente de UI pode inferir, relaxar ou sobrescrever elegibilidade de exclusão.

---

## 1. Arquitetura Atômica

| Nível | Papel | Componentes |
| :--- | :--- | :--- |
| **Átomos** | Primitivos indivisíveis de ação, seleção e status | `Checkbox`, `Button`, `ModeBadge` |
| **Moléculas** | Composição de átomos + micro-layout funcional | `VolumeMeter`, `NoticeCallout`, `CommandRow`, `StorageRow` |
| **Organismos** | Estruturas de navegação e chrome da janela macOS | `SidebarNav`, `WindowToolbar` |

### Regras Globais de Craft (Invariantes)
- **Tipografia fixa (5 níveis):** `12px`, `13px`, `14px`, `17px`, `24px`. Nunca usar fonte `< 12px` para corpo, caminhos ou metadados. Números de bytes, percentuais e contadores usam obrigatoriamente `font-variant-numeric: tabular-nums` + `--font-mono`.
- **Elevação única:** usar borda `1px solid var(--color-border)` **ou** sombra — nunca ambos na mesma camada. Nunca aninhar cards dentro de cards.
- **Sem ornamentos de template:** proibida barra lateral colorida em caixas arredondadas, proibido emoji/Unicode como ícone (usar SVG de traço consistente `1.2px–1.6px`), proibido gradiente em texto.
- **Superfícies do sistema:** estilizar `::selection`, `caret-color`, `:focus-visible` (`2px solid var(--color-primary-text)` com `outline-offset: 2px`) e scrollbars com tokens do tema.

---

## 2. Design Variables (Tokens)

No Paper, os tokens são planos (`--color-*-light` e `--color-*-dark`) por limitação de modos da ferramenta. Na implementação Svelte (`frontend/src/styles/tokens.css`), eles colapsam para **tokens semânticos únicos** trocados por `:root` (Light) e `:root[data-theme="dark"]` / `@media (prefers-color-scheme: dark)` (Dark):

### 2.1 Cores Semânticas

| Token Semântico (CSS) | Light (`:root`) | Dark (`[data-theme="dark"]`) | Uso & Contraste Mínimo |
| :--- | :--- | :--- | :--- |
| `--color-bg` | `#F6F7F9` | `#16181C` | Fundo base da janela e sidebar |
| `--color-surface` | `#FFFFFF` | `#1E2127` | Área principal de trabalho e listas |
| `--color-subtle` | `#EEF1F5` | `#262A32` | Hover sutil, trilhas de progresso, botões secundários |
| `--color-border` | `#DFE3EA` | `#2E333D` | Divisores hairline `1px` |
| `--color-text` | `#14171F` | `#F2F4F8` | Texto primário (`>= 15.8:1`) |
| `--color-text-secondary` | `#4B5362` | `#A8B1C0` | Texto secundário e caminhos (`>= 7.6:1`) |
| `--color-text-tertiary` | `#5C6474` | `#949EAE` | Metadados, timestamps e rótulos auxiliares (`>= 5.8:1`) |
| `--color-primary` | `#0B5CAD` | `#1E6FD9` | Fundo de CTA primário e checkbox marcado (`>= 4.8:1` com `#FFF`) |
| `--color-primary-text` | `#0B5CAD` | `#6BB0FF` | Texto/ícone ativo e anel de foco (`>= 6.7:1`) |
| `--color-primary-soft` | `#E5F0FC` | `#1D2F47` | Fundo de linha/aba selecionada |
| `--color-danger` | `#B81D24` | `#CC2F35` | CTA destrutivo e barra crítica (`>= 4.6:1` com `#FFF`) |
| `--color-danger-text` | `#B81D24` | `#FF8A8A` | Texto/badge de proteção crítica (`>= 6.4:1`) |
| `--color-danger-soft` | `#FCECEF` | `#341D20` | Superfície de callout/badge crítico |
| `--color-warn` | `#9A4D00` | `#F5A623` | Texto/badge de diagnóstico guiado e alerta (`>= 5.8:1`) |
| `--color-warn-soft` | `#FDF3E7` | `#312616` | Superfície de callout/badge de aviso |
| `--color-ok` | `#186A3B` | `#47C978` | Texto/badge reversível e espaço recuperado (`>= 6.1:1`) |
| `--color-ok-soft` | `#E9F6EE` | `#192F23` | Superfície de badge reversível / copiado |

### 2.2 Tipografia, Geometria e Layout

| Categoria | Tokens e Valores |
| :--- | :--- |
| **Fontes** | `--font-ui: -apple-system, BlinkMacSystemFont, "SF Pro Text", "Inter", sans-serif` · `--font-mono: "SF Mono", "JetBrains Mono", ui-monospace, monospace` |
| **Escala (`fontSize`)** | `--text-xs: 12px` · `--text-sm: 13px` · `--text-md: 14px` · `--text-lg: 18px` · `--text-xl: 24px` |
| **Pesos (`fontWeight`)** | `--font-weight-regular: 400` · `--font-weight-medium: 500` · `--font-weight-semibold: 600` |
| **Tracking** | `--tracking-hero: -0.02em` · `--tracking-heading: -0.015em` · `--tracking-body: 0em` · `--tracking-caps: 0.05em` |
| **Leading** | `--leading-tight: 1.2` · `--leading-normal: 1.45` |
| **Espaçamento** | `--spacing-1: 4px` · `--spacing-2: 8px` · `--spacing-3: 12px` · `--spacing-4: 16px` · `--spacing-6: 24px` |
| **Raios** | `--radius-sm: 4px` (badges, checkbox) · `--radius-md: 6px` (botões, linhas, inputs) · `--radius-lg: 10px` (callouts, painéis) · `--radius-window: 12px` |
| **Opacidade** | `--opacity-disabled: 45%` · `--opacity-glass: 82%` |
| **Contêineres** | `--breakpoint-min-desktop: 960px` · `--breakpoint-desktop: 1120px` · `--container-sidebar: 220px` (colapsado: `76px`) · `--container-inspector: 340px` |

### 2.3 Sistema de Movimento & Acessibilidade (Apple HIG)

| Token / Regra | Especificação |
| :--- | :--- |
| `--motion-press` | `transform 100ms ease-out` em `:active` (`scale(0.97)`), feedback imediato no `pointerdown` |
| `--motion-state` | `150ms cubic-bezier(0.2, 0.8, 0.2, 1)` para cor, borda, opacidade e estado de checkbox/badge |
| `--motion-panel` | Critically damped spring (`damping: 1.0, response: 0.3s` — CSS aproximado: `240ms cubic-bezier(0.22, 1, 0.36, 1)`), **zero overshoot/bounce** em painéis de utilitário |
| **Interruptibilidade** | Toda transição de painel (colapsar sidebar, abrir inspetor) parte do valor atual sem bloquear input |
| **`prefers-reduced-motion: reduce`** | Desativa translações/escalas (`transform: none`), mantém cross-fade curto (`opacity 150ms ease`) ou troca estática |
| **`prefers-reduced-transparency: reduce`** | Remove `backdrop-filter`, eleva superfícies translúcidas para `var(--color-bg)` sólido |
| **`prefers-contrast: more`** | Reforça bordas para `1px solid var(--color-text-tertiary)` e remove transparência |

---

## 3. Design Specs por Componente

### ÁTOMOS

#### 3.1 `Checkbox`
- **Nível:** Átomo (sem dependências internas).
- **Normas:** Usado exclusivamente para seleção binária de itens **elegíveis** (quarentena, remoção em lote, presets em Ajustes). **Nunca** renderizar checkbox desabilitado para itens `guided` ou `protected` em `StorageRow` — usar ícone de cadeado para comunicar proteção de política.
- **Design Variables:** `--radius-sm`, `--color-primary` (checked bg/border), `--color-text-tertiary` (unchecked border), `--opacity-disabled`, `#FFFFFF` (checkmark SVG `1.6px` stroke).
- **Animações:** Press em `pointerdown` (`scale(0.94)`, `100ms ease-out`); preenchimento de cor e aparição do checkmark em `140ms ease-out`. Em `prefers-reduced-motion: reduce`, troca instantânea de estado sem escala.
- **Comportamento & Acessibilidade:** Controle nativo `<input type="checkbox">` (ou `role="checkbox"` com `aria-checked`) com área clicável mínima de `24×24px` (mesmo com visual `15×15px`), `Space` alterna, foco visível `2px` externo. Suporta estado `indeterminate` no cabeçalho de seleção em lote.
- **Limites:** Nunca carrega texto embutido (o rótulo pertence à molécula pai via `<label>`). Tamanho visual fixo `15×15px` (`flex-shrink: 0`) para não deformar em linhas estreitas.

#### 3.2 `Button`
- **Nível:** Átomo (`variant`: `primary` | `secondary` | `danger`; `disabled`; slot `children`).
- **Normas:** Máximo **1 botão `primary`** por barra/rodapé. `danger` reservado apenas para ações irreversíveis (`Remover permanentemente`, `Confirmar remoção`). Em diálogos destrutivos, o botão `secondary` (`Cancelar`) recebe foco inicial obrigatório. Rótulo sempre verbo específico da ação (nunca "OK" ou "Sim").
- **Design Variables:** Altura fixa `28px`, padding horizontal `12px`, `--radius-md`, `--font-ui`, `--text-xs`, `--font-weight-medium`, `--color-primary` / `--color-danger` / `--color-subtle`, `--color-border`, `--opacity-disabled`.
- **Animações:** Feedback imediato em `:active` (`transform: scale(0.97)`, `100ms ease-out`); hover eleva luminosidade/fundo em `140ms ease-out`. Em `prefers-reduced-motion: reduce`, remove `scale` e mantém apenas transição de cor.
- **Comportamento & Acessibilidade:** Elemento nativo `<button type="button">`, `Enter`/`Space` acionam, `disabled` bloqueia foco/clique (ou `aria-disabled="true"` quando houver tooltip explicando o bloqueio de política). Durante operações assíncronas (`Escanear`, `Remover`), preserva largura mínima para evitar *layout shift*.
- **Limites:** Texto sempre em linha única (`white-space: nowrap`), máximo recomendado de 24 caracteres. Sem ícones soltos sem `aria-label`.

#### 3.3 `ModeBadge`
- **Nível:** Átomo (`tone`: `reversible` | `guided` | `protected`; `label`).
- **Normas:** Traduz visualmente a decisão de `internal/policy` sem nunca ser clicável ou parecer botão. Cada `tone` tem rótulo curto sincronizado via i18n (`Reversível`, `Guiado`, `Protegido`). Nunca depender só de cor — o rótulo textual é obrigatório.
- **Design Variables:** Altura `20px`, padding `0 7px`, `--radius-sm`, `--text-xs`, `--font-weight-medium`; pares `(--color-ok-soft / --color-ok)`, `(--color-warn-soft / --color-warn)`, `(--color-danger-soft / --color-danger-text)`.
- **Animações:** Estático. Troca de estado (se reclassificado após scan) usa cross-fade de `150ms ease-out`.
- **Comportamento & Acessibilidade:** Elemento não interativo (`<span>`), contraste mínimo `>= 5.8:1` em ambos os temas. Em `prefers-contrast: more`, ganha `1px solid currentColor`.
- **Limites:** Máximo 1–2 palavras (`<= 14` caracteres), `white-space: nowrap`, `flex-shrink: 0`. Nunca empilhar mais de 1 `ModeBadge` por linha.

---

### MOLÉCULAS

#### 3.4 `VolumeMeter`
- **Nível:** Molécula (primitivos de texto tabular + barra de progresso).
- **Normas:** Exibe uso do volume APFS local no rodapé da `SidebarNav`. Troca de severidade automática por limiar: `normal` (`< 75%`), `warn` (`75%–89%`), `danger` (`>= 90%`).
- **Design Variables:** Padding `10px 12px`, `--radius-md`, `--color-surface`, `--color-border`, trilha `5px` (`--color-subtle`), preenchimento (`--color-primary-text` / `--color-warn` / `--color-danger`), `--font-mono` tabular no percentual e resumo (`342 / 500 GB`).
- **Animações:** Largura da barra animada com `width 260ms cubic-bezier(0.22, 1, 0.36, 1)` (sem bounce). Em `prefers-reduced-motion: reduce`, atualização imediata.
- **Comportamento & Acessibilidade:** `role="progressbar"`, `aria-valuenow`, `aria-valuemin="0"`, `aria-valuemax="100"`, `aria-label` com nome do volume e espaço livre.
- **Limites:** Percentual obrigatoriamente clampado em `[0, 100]`. Se o volume não puder ser lido (`null`), exibe estado neutro `—` sem inventar `0%`. Ocultado quando `SidebarNav` está `collapsed`.

#### 3.5 `NoticeCallout`
- **Nível:** Molécula (título + corpo com contraste semântico).
- **Normas:** Comunica decisões de política (`Protegido`, `Somente diagnóstico guiado`), avisos de alterações não salvas e confirmações destrutivas. Usa **borda completa `1px`** + fundo soft (nunca borda unilateral grossa).
- **Design Variables:** Padding `10px 12px`, `--radius-lg`, gap `4px`, `--text-xs`, `--leading-normal`; pares `warn` (`--color-warn-soft`, `--color-warn`) e `danger` (`--color-danger-soft`, `--color-danger-text`, borda `--color-danger`).
- **Animações:** Entrada em painel/confirmação com `opacity 160ms ease-out` (sem slide vertical brusco).
- **Comportamento & Acessibilidade:** `role="status"` para `warn` informativo; `role="alert"` apenas para falhas/bloqueios críticos ou confirmações destrutivas. Texto selecionável para cópia de diagnóstico.
- **Limites:** Título em 1 linha (`<= 60` chars); corpo objetivo em até 3 linhas (`<= 220` chars) sempre nomeando causa + próximo passo.

#### 3.6 `CommandRow`
- **Nível:** Molécula (bloco monospace + ação de cópia).
- **Normas:** Exclusivo para comandos **estritamente somente leitura** vindos do backend (`docker system df -v`, `tmutil listlocalsnapshots /`, etc.). Nunca executa comando — apenas copia para o clipboard com confirmação explícita.
- **Design Variables:** Padding `8px 10px`, `--radius-md`, `--color-bg` (Dark) / `--color-subtle` (Light), `--color-border`, `--font-mono`, `--text-xs`; pílula de ação (`height: 22px`, `--radius-sm`, alterna para `--color-ok-soft` / `--color-ok` quando `copied`).
- **Animações:** Transição do botão `Copiar → Copiado` em `150ms ease-out`, retorno automático após `1800ms`. Press em `100ms ease-out`.
- **Comportamento & Acessibilidade:** Texto do comando selecionável (`user-select: text`); botão `Copiar` focado independentemente com `aria-live="polite"` anunciando `"Comando copiado"`. Tooltip completo via `title` quando truncado.
- **Limites:** Comando longo trunca com `text-overflow: ellipsis` em `1` linha (ou scroll horizontal suave sem quebrar o botão `Copiar`, que mantém `flex-shrink: 0`).

#### 3.7 `StorageRow`
- **Nível:** Molécula — compõe **`Checkbox`** (Átomo) + **`ModeBadge`** (Átomo) + barra proporcional + leitura tabular.
- **Normas:** Unidade padrão da lista de áreas em `Visão Geral`. Itens `reversible` mostram `Checkbox` sempre visível (marcado ou desmarcado) na coluna esquerda; itens `guided` e `protected` mostram cadeado sutil no mesmo slot de `18px` para manter alinhamento vertical perfeito. Clicar na linha seleciona para o **Inspetor**; clicar no `Checkbox` alterna seleção para quarentena.
- **Design Variables:** Padding `10px 12px`, gap `10px`, borda inferior `1px solid var(--color-border)`, selecionado `--color-primary-soft`; título `--text-sm` `500`, caminho `--font-mono` `--text-xs` `--color-text-tertiary`, barra `68×5px`, tamanho `--font-mono` `--text-sm` `600` (`width: 72px`, alinhado à direita).
- **Animações:** Hover/seleção de fundo em `120ms ease-out`; barra proporcional anima em `220ms cubic-bezier(0.22, 1, 0.36, 1)` após novo scan. Zero movimento lateral no hover.
- **Comportamento & Acessibilidade:** Navegação por setas `↑`/`↓` na lista, `Enter` abre/foca detalhes no Inspetor, `Space` alterna o `Checkbox` se `mode === 'reversible'` (no-op silencioso com anúncio de proteção em `guided`/`protected`).
- **Limites:** `title` e `path` usam `min-width: 0` + `text-overflow: ellipsis` para suportar caminhos de >120 caracteres sem empurrar a barra ou o tamanho. `barPercent` clampado em `[2, 100]` para itens >0 B sempre terem barra visível. Funciona sem quebra até `960px` de largura total da janela.

---

### ORGANISMOS

#### 3.8 `SidebarNav`
- **Nível:** Organismo — compõe **`VolumeMeter`** (Molécula) + controles nativos de janela + lista de navegação primária.
- **Normas:** Source list nativa macOS (`TitleBarHiddenInset`). Colapsável via botão dedicado no topo ou atalho `⌃⌘S` (`220px` expandida → `56px` rail compacto com iniciais/ícones + tooltips). Mantém contadores tabulares sincronizados para `Histórico`, `Quarentena` e `Snapshots APFS`.
- **Design Variables:** Largura `--container-sidebar` (`220px`) / `56px`, fundo `--color-bg` (com translucidez `--opacity-glass` + `backdrop-filter: blur(20px)` quando permitido pelo OS), divisor direito `1px solid var(--color-border)`, item ativo `--color-primary-soft` + `--color-primary-text` (`height: 30px`, `--radius-md`).
- **Animações:** Colapso/expansão de largura em `220ms cubic-bezier(0.22, 1, 0.36, 1)` (critically damped, interruptível) com cross-fade dos rótulos (`140ms ease-out`). Em `prefers-reduced-motion: reduce`, alterna largura sem animação. Em `prefers-reduced-transparency: reduce`, fundo 100% opaco.
- **Comportamento & Acessibilidade:** Landmark `<nav aria-label="Navegação principal">`, item atual com `aria-current="page"`, botão de colapso com `aria-expanded` e `aria-keyshortcuts="Control+Meta+S"`. Estado `collapsed` persistido em preferência local da UI.
- **Limites:** Em largura mínima da janela (`960px`), o colapso libera `164px` extras para `Main AreaList` + `Inspector`. Contadores > `999` formatam como `999+` para não invadir o rótulo.

#### 3.9 `WindowToolbar`
- **Nível:** Organismo — compõe **`Button`** (Átomo) no slot `actions` + botão opcional de sidebar + título/subtítulo da visão.
- **Normas:** Barra superior fixa (`48px`) de cada visão principal. Área arrastável da janela (`--wails-draggable: drag`), com botões e inputs explicitamente em `--wails-draggable: no-drag`. Exibe título da tela (`--text-lg`, `600`), metadado de frescor (`14 áreas · há 2 min`) e no máximo 2 ações principais no slot `actions`.
- **Design Variables:** Altura `48px`, padding `0 16px`, `--color-surface`, borda inferior `1px solid var(--color-border)`, `--tracking-heading`.
- **Animações:** Apenas transição de borda/sombra sutil ao rolar o conteúdo abaixo (`150ms ease-out`). Nunca usar animações de entrada de página na toolbar.
- **Comportamento & Acessibilidade:** Landmark `<header>`, título semântico `<h1>` (um por visão). Botões no slot `actions` mantêm ordem de tabulação previsível da esquerda para a direita.
- **Limites:** `subtitle` trunca com `ellipsis` em telas estreitas (`960px`) antes de comprimir `title` ou `actions`. Nunca colocar mais de 2 botões principais na barra (filtros secundários vão na faixa dedicada abaixo da toolbar).

---

## 4. Checklist de Implementação (Svelte 5 + Go/Wails)
1. **Janela macOS (`main.go`):** `TitleBarHiddenInset`, `MinWidth: 960`, `Width: 1120`, `Height: 700`.
2. **Tokens (`frontend/src/styles/tokens.css`):** Criar variáveis semânticas Light/Dark + media queries `prefers-reduced-motion`, `prefers-reduced-transparency`, `prefers-contrast`.
3. **Componentes (`frontend/src/components/atoms|molecules|organisms/`):** Espelhar os 9 contratos acima 1:1 com a biblioteca do Paper.
4. **Gate de qualidade:** `impeccable detect --json --changed`, `node scripts/verify-validation.mjs --base origin/control-room --strict-tools --out /tmp/diskledger-validation` e `node scripts/e2e/run.mjs --out /tmp/diskledger-e2e`.
