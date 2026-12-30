import type { MessageKey } from "./en-US";

export const ptBR: Record<MessageKey, string> = {
  // Topbar
  "topbar.tabsAria": "Modos de visualização",
  "topbar.tabOverview": "Visão Geral",
  "topbar.tabDumps": "Dumps .hprof",
  "topbar.tabQuarantine": "Quarentena",
  "topbar.tabHistory": "Histórico",
  "topbar.tabSettings": "Configurações",
  "topbar.volumeTooltip": "Volume principal: {used} usados de {total} ({available} livres)",
  "topbar.volumeTooltipFallback": "Capacidade do volume principal",
  "topbar.freeSuffix": "livres",
  "topbar.themeToLight": "Mudar para aparência clara",
  "topbar.themeToDark": "Mudar para aparência escura",
  "topbar.themeLight": "Claro",
  "topbar.themeDark": "Escuro",
  "topbar.stop": "Parar",
  "topbar.rescan": "Nova varredura",

  // ScanHub
  "hub.titleIdle": "Pronto para analisar o espaço em disco",
  "hub.titleDumps": "Buscando dumps JVM (.hprof)…",
  "hub.titleMeasuring": "Verificando áreas de armazenamento ({completed}/{total})",
  "hub.titleStarting": "Iniciando varredura somente leitura…",
  "hub.subtitleIdle":
    "A varredura é somente leitura. Nenhum arquivo é alterado até você escolher mover para a quarentena reversível.",
  "hub.subtitleScanning":
    "Coletando áreas e dumps configurados; os resultados abrem assim que a busca concluir ou se você parar.",
  "hub.startScan": "Iniciar Varredura",
  "hub.readOnly": "Somente leitura",
  "hub.stop": "Parar",
  "hub.volumeLine": "{available} livres de {total} no volume principal",
  "hub.defaultSummary": "Configuração padrão · 30s · arquivo grande ≥ 100 MiB",
  "hub.groupsSummary": "{count} grupo(s){extras}",
  "hub.groupsExtras": " + {count} pasta(s)",
  "hub.dumpsSummary": "Dumps .hprof",
  "hub.depthShort": "prof. {depth}",
  "hub.largeShort": "grande ≥ {mib} MiB",
  "hub.configure": "Configurar",
  "hub.liveScanningDumps": "Percorrendo pastas configuradas para .hprof…",
  "hub.livePreparing": "Preparando medição de áreas…",
  "hub.areasMeasured": "Áreas medidas:",
  "hub.dumpsFound": "Dumps .hprof:",
  "hub.elapsed": "Tempo:",

  // AreaList
  "list.dumpsHeading": "Dumps JVM (.hprof)",
  "list.overviewHeading": "Visão Geral do Mac",
  "list.overviewCrumb": "Visão Geral",
  "list.largeFilesPrefix": "Arquivos grandes (>=",
  "list.largeFilesAria": "Tamanho mínimo em MiB para arquivos grandes",
  "list.resumingArea": "Retomando {path} (120s)…",
  "list.measuring": "Medindo {completed}/{total}",
  "list.scanning": "Escaneando…",
  "list.filesFound": "{count} arquivo(s) encontrado(s)",
  "list.depthItems": "Profundidade 1 · {count} item(ns)",
  "list.areasDone":
    "{done}/{total} áreas concluídas · espaço ocupado não soma nem garante recuperação",
  "list.showHiddenSmall": "+{count} < {mib} MiB",
  "list.hideSmall": "ocultar < {mib} MiB",
  "list.ageFilterAria": "Filtrar por idade mínima da última modificação",
  "list.ageAll": "Qualquer idade",
  "list.ageDays": "≥ {days}d atrás",
  "list.allNewerThanAgeTitle": "Todos os {count} item(ns) foram modificados nos últimos {days} dias.",
  "list.allNewerThanAgeSub": "Reduza ou limpe o filtro de idade para ver áreas modificadas recentemente.",
  "list.clearAgeFilter": "Mostrar qualquer idade",
  "list.legendAria": "Entender cores das barras e tags de risco",
  "list.legendButton": "Cores",
  "list.legendDialogAria": "Significado das cores e tags",
  "list.legendTitle": "O que cada cor indica",
  "list.legendBlueTitle": "Azul · Quarentena reversível",
  "list.legendBlueDesc":
    "Caches técnicos, dumps .hprof ou arquivos elegíveis. Podem ir para a Quarentena com restauração.",
  "list.legendRedTitle": "Vermelho · Crítico (não apagar)",
  "list.legendRedDesc":
    "Discos virtuais (ex.: Docker.raw), sistema, .git e backups. Apagar manualmente pode destruir dados ou quebrar apps.",
  "list.legendGrayTitle": "Cinza · Protegido / Guiado",
  "list.legendGrayDesc":
    "Apps, simuladores e pastas pessoais. Somente leitura aqui ou limpeza guiada na ferramenta externa.",
  "list.colAllocated": "Alocado",
  "list.colPath": "Área / Caminho",
  "list.colAction": "Ação",
  "list.listboxAria": "Áreas de armazenamento",
  "list.emptyScanningDumps": "Procurando arquivos .hprof…",
  "list.emptyScanningAreas": "Medindo áreas de armazenamento…",
  "list.emptyScanningSub": "Os resultados aparecem em tempo real conforme cada medição termina.",
  "list.emptyDumpsTitle": "Nenhum dump .hprof encontrado.",
  "list.emptyDumpsSub": "Nenhum arquivo corresponde às pastas e filtros definidos em Configurações.",
  "list.emptyFolderTitle": "Pasta sem itens listáveis.",
  "list.emptyFolderSub": "Ative “Arquivos grandes” acima ou volte para a Visão Geral.",
  "list.emptyDefaultTitle": "Nenhuma área medida ainda.",
  "list.emptyDefaultSub": "Clique em Nova varredura na barra superior para iniciar o diagnóstico.",
  "list.allBelowMinTitle": "Todos os {count} item(ns) estão abaixo de {mib} MiB.",
  "list.allBelowMinSub":
    "Ajuste o limite mínimo em Configurações ou exiba temporariamente todos os itens.",
  "list.showAll": "Mostrar todos ({count})",
  "list.selectAria": "Selecionar {label}",
  "list.tagCritical": "Crítico",
  "list.tagCriticalTitle": "Área crítica — clique na linha para ver o motivo",
  "list.btnOpen": "Abrir",
  "list.tagDoNotDelete": "Não apagar",
  "list.tagDoNotDeleteTitle": "Não apagar manualmente — clique para ver o motivo",
  "list.tagReversible": "Reversível",
  "list.tagGuided": "Guiado",
  "list.tagReadOnly": "Somente leitura",
  "list.attentionDivider": "Incompletas ou bloqueadas ({count}) — não contadas como vazias",
  "list.attentionPermission":
    "Sem permissão (TCC) — conceda Acesso Total ao Disco em Ajustes do Sistema > Privacidade e Segurança para medir esta área.",
  "list.attentionTimeout": "Tempo limite atingido — retome isoladamente com orçamento de 120s.",
  "list.attentionFallback": "Área incompleta durante a varredura.",
  "list.btnResuming": "Retomando…",
  "list.btnResume": "Retomar (120s)",
  "list.tagFullDiskAccess": "Acesso Total",
  "list.subPartial": "medição parcial",
  "list.subHardlink": "hard link duplicado",
  "list.subSymlink": "symlink ignorado",
  "list.subMount": "outro volume ignorado",
  "list.reclaimableShort": "{size} liberável",
  "list.reclaimableTitle":
    "Privado / realmente liberável no APFS (descontando blocos compartilhados por clones ou snapshots locais)",
  "list.footerEmpty": "Selecione itens elegíveis para mover à Quarentena reversível.",
  "list.footerNote": "APFS · somente leitura até agir",
  "list.footerSelected": "{count} selecionado(s) · {size} alocados",
  "list.btnClear": "Limpar",
  "list.btnStaging": "Movendo…",
  "list.btnStage": "Mover para Quarentena",

  // Inspector
  "insp.aria": "Inspetor de área selecionada",
  "insp.empty":
    "Selecione uma linha para inspecionar o caminho completo, bytes alocados vs. lógicos e a ação segura disponível.",
  "insp.allocatedLabel": "Alocado em disco",
  "insp.allocatedBlocksLabel": "Blocos alocados",
  "insp.privateLabel": "Privado / Liberável",
  "insp.logicalLabel": "Tamanho lógico",
  "insp.logicalLimitLabel": "Limite lógico",
  "insp.riskLabel": "Risco",
  "insp.modeLabel": "Modo",
  "insp.modified": "Modificado {age}",
  "insp.hardLinks": "{count} hard links",
  "insp.partialMeasure": "Medição parcial (subitens bloqueados)",
  "insp.safeAlternativeLabel": "Alternativa segura:",
  "insp.tccTitle": "Acesso negado pelo macOS (TCC).",
  "insp.tccBody":
    "Esta área não foi contada como vazia. Conceda Acesso Total ao Disco em Ajustes do Sistema > Privacidade e Segurança para medir o espaço ocupado.",
  "insp.guidanceLabel": "Orientação:",
  "insp.sparseDetail":
    "Arquivo esparso: o tamanho lógico ({logical}) excede os blocos alocados ({allocated}). Apenas blocos alocados consomem disco.",
  "insp.sparseVmDetail":
    "Disco esparso de VM: o limite lógico ({logical}) é a capacidade virtual máxima, enquanto os blocos alocados ({allocated}) mostram o uso real no SSD.",
  "insp.sharedApfsDetail":
    "Blocos compartilhados no APFS: {shared} de {allocated} estão retidos por clones ou snapshots locais; apagar agora liberaria cerca de {private} imediatamente.",
  "insp.apfsNote":
    "Em APFS, espaço alocado não garante recuperação imediata ao apagar (clones, snapshots locais e hard links podem manter os blocos).",
  "insp.guidedCmdLabel": "Comando somente leitura",
  "insp.guidedCmdsLabel": "Comandos guiados (somente cópia)",
  "insp.copyCmdAria": "Copiar comando {command}",
  "insp.btnRetrying": "Retomando área (120s)…",
  "insp.btnRetry": "Retomar só esta área (120s)",
  "insp.permReadOnlyTitle": "Somente leitura:",
  "insp.permReadOnlyBody": "sem permissão para inspecionar ou alterar este caminho.",
  "insp.btnExploreChildren": "Explorar filhos da pasta",
  "insp.btnStaging": "Movendo para Quarentena…",
  "insp.btnStage": "Mover para Quarentena",
  "insp.btnReveal": "Abrir no Finder",
  "insp.btnCopyCmd": "Copiar comando",
  "insp.protectedReadOnlyTitle": "Somente leitura:",
  "insp.protectedReadOnlyBody":
    "caminho protegido pela política de segurança do DiskLedger. Nenhuma ação destrutiva ou de quarentena é permitida aqui.",

  // QuarantineView
  "quarantine.aria": "Quarentena reversível",
  "quarantine.btnClose": "Fechar",
  "quarantine.emptyTitle": "Quarentena vazia.",
  "quarantine.emptySub":
    "Itens movidos da Visão Geral ou de Dumps .hprof aparecem aqui primeiro — reversíveis com 1 clique antes de liberar espaço real em disco.",
  "quarantine.bannerCount": "{count} item(ns) na quarentena",
  "quarantine.bannerOccupying": "{size} ainda ocupando disco",
  "quarantine.bannerSub":
    "Enquanto estiverem aqui, todos os itens continuam ocupando espaço e podem ser restaurados ao caminho original com 1 clique. Para liberar espaço real, confirme o esvaziamento.",
  "quarantine.btnFreeSpace": "Liberar espaço real…",
  "quarantine.movedAt": "{category} · movido {when}",
  "quarantine.statusMissing": "Ausente no disco",
  "quarantine.statusOnDisk": "Ainda em disco",
  "quarantine.btnRestoring": "Restaurando…",
  "quarantine.btnRestore": "Restaurar",
  "quarantine.modalTitle": "Liberar espaço real definitivamente?",
  "quarantine.modalBody":
    "Você está prestes a apagar permanentemente {count} item(ns) ({size} alocados) da quarentena do DiskLedger.",
  "quarantine.modalWarn":
    "Esta ação remove permanentemente apenas os itens dentro da quarentena do DiskLedger — sua Lixeira do macOS não é tocada. O espaço real liberado depende de clones, hard links e snapshots do APFS.",
  "quarantine.btnCancel": "Cancelar",
  "quarantine.btnPurging": "Apagando…",
  "quarantine.btnPurgeConfirm": "Apagar definitivamente",
  "quarantine.snapshotsCalloutTitle": "{count} snapshot(s) local(is) APFS ativo(s)",
  "quarantine.snapshotsCalloutBody":
    "Snapshots locais podem manter arquivos excluídos alocados como espaço purgável até que o macOS os remova ou reduza.",
  "quarantine.snapshotsViewBtn": "Ver Snapshots",

  // APFS Local Snapshots Drawer
  "snapshots.pillLabel": "Snapshots APFS · {count}",
  "snapshots.pillAria": "Alternar painel de snapshots locais APFS ({count} encontrado(s))",
  "snapshots.aria": "Snapshots locais APFS",
  "snapshots.title": "Snapshots Locais APFS",
  "snapshots.subtitle":
    "Visão somente leitura dos snapshots locais que podem reter espaço purgável após a exclusão.",
  "snapshots.btnRefresh": "Atualizar",
  "snapshots.btnRefreshing": "Atualizando…",
  "snapshots.btnClose": "Fechar",
  "snapshots.loading": "Consultando snapshots locais via tmutil…",
  "snapshots.unavailableTmutilTitle": "tmutil não está disponível",
  "snapshots.unavailableTmutilBody":
    "A inspeção de snapshots locais APFS exige o utilitário tmutil do macOS, não encontrado neste sistema.",
  "snapshots.unavailableQueryTitle": "Não foi possível consultar os snapshots locais",
  "snapshots.unavailableQueryBody":
    "O tmutil retornou um erro ao listar os snapshots locais nos volumes verificados.",
  "snapshots.emptyTitle": "Nenhum snapshot local encontrado",
  "snapshots.emptyBody":
    "Nenhum snapshot local APFS está retendo espaço purgável nos volumes verificados no momento.",
  "snapshots.kindTimeMachine": "Time Machine",
  "snapshots.kindSystem": "Gerenciado pelo macOS",
  "snapshots.volumeLabel": "Volume {volume}",
  "snapshots.copyDeleteCmd": "Copiar comando",
  "snapshots.copyDeleteCmdAria": "Copiar comando de exclusão para {name}",
  "snapshots.thinLabel":
    "Comando guiado de redução (sugestão somente leitura — execute manualmente no Terminal)",
  "snapshots.copyThinCmd": "Copiar comando",
  "snapshots.copyThinCmdAria": "Copiar comando guiado de redução",
  "snapshots.checkedAt": "Verificado em {when}",

  // Export Diagnostic Report
  "export.button": "Exportar",
  "export.buttonAria": "Exportar relatório de diagnóstico",
  "export.menuAria": "Opções de formato de exportação",
  "export.markdownTitle": "Markdown (.md)",
  "export.markdownDesc": "Resumo legível com tabelas e orientações.",
  "export.jsonTitle": "JSON (.json)",
  "export.jsonDesc": "Relatório estruturado (esquema v1) com caminhos ocultados.",
  "export.exporting": "Exportando…",
  "export.toastSaved": "Relatório salvo em {path}",
  "export.toastError": "Erro ao exportar relatório: {error}",

  // SettingsView
  "settings.title": "Configurações de Varredura",
  "settings.subtitlePrefix": "Salvas em",
  "settings.subtitleSuffix": "As travas de segurança de quarentena continuam sempre ativas.",
  "settings.sectionGeneral": "Idioma e Aparência",
  "settings.languageLabel": "Idioma da interface",
  "settings.languageDesc":
    "A pré-visualização aplica na hora; clique em Salvar configurações para manter ao reabrir",
  "settings.languageAuto": "Automático (sistema)",
  "settings.languageEnUS": "English (US)",
  "settings.languagePtBR": "Português (Brasil)",
  "settings.sectionWhat": "O que pesquisar",
  "settings.presetDocker": "Containers (Docker, OrbStack, Colima/Lima)",
  "settings.presetDockerDesc":
    "Docker.raw · OrbStack data.img (~8 TB esparso) · mount ~/OrbStack · Colima/Lima diffdisk · modo guiado",
  "settings.presetSimulators": "Xcode e CoreSimulator",
  "settings.presetSimulatorsDesc":
    "CoreSimulator (usuário/sistema) e Xcode DerivedData · modo guiado",
  "settings.presetAiModels": "Modelos e caches de IA / LLM locais",
  "settings.presetAiModelsDesc":
    "Ollama, Hugging Face, LM Studio e PyTorch/MLX · modo somente leitura / guiado",
  "settings.presetPackageStores": "Package stores e caches modernos",
  "settings.presetPackageStoresDesc":
    "uv, pnpm, bun, Cargo (CARGO_HOME + target/), Go (GOCACHE/GOMODCACHE), Playwright e brew · modo guiado",
  "settings.presetAgentWorktrees": "Git worktrees de agentes de código",
  "settings.presetAgentWorktreesDesc":
    "Worktrees do Claude Code, Codex e Cursor · worktrees sujas ficam estritamente somente leitura",
  "settings.presetApps": "Aplicativos",
  "settings.presetAppsDesc": "/Applications · modo guiado",
  "settings.presetBuildCaches": "Caches de build e pacotes",
  "settings.presetBuildCachesDesc": "Gradle, npm, Yarn, nvm e pub-cache",
  "settings.presetUserCaches": "Caches do usuário e ferramentas locais",
  "settings.presetUserCachesDesc": "~/.cache · ~/Library/Caches · ~/.local",
  "settings.presetPersonal": "Pastas pessoais",
  "settings.presetPersonalDesc":
    "~/Downloads · ~/Workspace (raízes protegidas; drill-down para arquivos)",
  "settings.presetDumps": "Incluir dumps .hprof na varredura principal",
  "settings.presetDumpsDesc":
    "Preenche automaticamente a aba Dumps .hprof ao clicar em Iniciar Varredura",
  "settings.sectionWhere": "Onde pesquisar e exclusões",
  "settings.customRootsLabel": "Pastas extras na Visão Geral",
  "settings.customRootsDesc": "Adicione diretórios fora dos presets padrão (ex.: ~/Movies).",
  "settings.btnAddFolder": "Adicionar pasta…",
  "settings.customRootPlaceholder": "~/Movies ou /caminho/da/pasta",
  "settings.btnInclude": "Incluir",
  "settings.removeRootAria": "Remover {path}",
  "settings.excludedLabel": "Padrões excluídos",
  "settings.excludedDesc":
    "Aplicados na busca de dumps .hprof e arquivos grandes recursivos (separados por vírgula)",
  "settings.dumpFoldersLabel": "Pastas de busca para dumps .hprof",
  "settings.dumpFoldersDesc": "Uma pasta por linha (aceita ~/ e $HOME)",
  "settings.sectionLimits": "Limites de varredura e profundidade",
  "settings.budgetLabel": "Orçamento total da varredura",
  "settings.budgetDesc": "Tempo máximo antes de marcar áreas restantes como timeout (5–3600s)",
  "settings.timeoutLabel": "Timeout por área individual",
  "settings.timeoutDesc": "Evita que uma pasta lenta bloqueie as demais (1–3600s)",
  "settings.depthLabel": "Profundidade na Visão Geral",
  "settings.depthDesc":
    "0 mede apenas a raiz de cada área; 1 lista filhos imediatos já na primeira passada",
  "settings.depth0": "0 — Raízes (mais rápido)",
  "settings.depth1": "1 — Filhos imediatos",
  "settings.maxChildrenLabel": "Máximo de filhos por pasta",
  "settings.maxChildrenDesc": "Limite de entradas inspecionadas ao explorar uma pasta (10–2000)",
  "settings.minDisplayLabel": "Tamanho mínimo para exibir na lista",
  "settings.minDisplayDesc": "0 MiB exibe tudo; valores maiores ocultam itens pequenos da lista",
  "settings.sectionLarge": "Arquivos grandes e Dumps .hprof",
  "settings.largeFileLabel": "Considerar “arquivo grande” a partir de",
  "settings.largeFileDesc": "Threshold padrão usado na busca recursiva de arquivos grandes",
  "settings.includeLargeLabel": "Buscar arquivos grandes por padrão ao abrir pastas",
  "settings.includeLargeDesc": "Ativa automaticamente o filtro de arquivos grandes no drill-down",
  "settings.dumpMinSizeLabel": "Tamanho mínimo de dump .hprof",
  "settings.dumpMinSizeDesc": "Arquivos .hprof menores que este valor são ignorados",
  "settings.dumpMinAgeLabel": "Idade mínima de dump .hprof",
  "settings.dumpMinAgeDesc": "0 inclui dumps recentes; padrão 7 dias",
  "settings.unitDays": "dias",
  "settings.appDetectionLabel": "Detectar aplicativo de origem (.hprof)",
  "settings.appDetectionDesc": "Identifica Android Studio, IntelliJ, Gradle, Eclipse, etc.",
  "settings.btnReset": "Restaurar padrões",
  "settings.btnSaving": "Salvando…",
  "settings.btnSave": "Salvar configurações",
  "settings.fallbackTitle": "Não foi possível carregar as configurações",
  "settings.fallbackLoading": "Carregando preferências…",
  "settings.btnRestoring": "Restaurando…",

  // App toasts & dialogs
  "toast.settingsSavedRescan": "Configurações salvas — clique em Nova varredura para aplicar",
  "toast.settingsSaved": "Configurações salvas",
  "toast.settingsReset": "Configurações restauradas para o padrão",
  "toast.selectDirTitle": "Selecionar pasta para varredura",
  "toast.selectDirError": "Erro ao selecionar pasta: {error}",
  "toast.scanStartError": "Erro ao iniciar varredura: {error}",
  "toast.inspectError": "Erro ao inspecionar pasta: {error}",
  "toast.dumpsError": "Erro ao procurar dumps: {error}",
  "toast.retryError": "Erro ao retomar área: {error}",
  "toast.quarantineRefreshed": "Quarentena atualizada",
  "toast.overlapAdjusted": "Seleção sobreposta ajustada para evitar contagem duplicada",
  "toast.stagedCount": "{count} item(ns) movido(s) para Quarentena (reversível)",
  "toast.commandCopied": "Comando copiado para a área de transferência",
  "toast.commandCopyFailed": "Não foi possível copiar o comando automaticamente",
  "toast.revealError": "Não foi possível abrir no Finder: {error}",
  "toast.restoredTo": "Restaurado para {path}",
  "toast.purgedCount": "{count} item(ns) apagado(s) definitivamente · audit log atualizado",
  "toast.scanEndedError": "Varredura encerrada com erro: {error}",
  "toast.scanStopped": "Varredura interrompida",
  "toast.areaResumed": "Área retomada: {path}",

  // Categories, Risk, ActionMode, Status
  "cat.virtual_disk": "Disco virtual",
  "cat.simulators": "Simuladores Xcode",
  "cat.ai_models": "Modelos de IA / LLM",
  "cat.developer_tools": "Ferramentas de desenvolvimento",
  "cat.cache_location": "Cache",
  "cat.development_artifacts": "Artefatos de build",
  "cat.possible_dump": "Dump .hprof",
  "cat.applications": "Aplicativos",
  "cat.personal_files": "Arquivos pessoais",
  "cat.backups": "Backups",
  "cat.repository_metadata": "Metadados de repositório (.git)",
  "cat.system": "Sistema",
  "cat.unknown": "Área de armazenamento",

  "risk.high": "Alto",
  "risk.medium": "Médio",
  "risk.low": "Baixo",

  "mode.quarantine": "Quarentena",
  "mode.guided": "Guiado",
  "mode.readonly": "Somente leitura",

  "status.timeout": "timeout",
  "status.permission_denied": "sem permissão",
  "status.not_scanned": "não escaneado",
  "status.cancelled": "cancelado",
  "status.partial": "parcial",
  "status.skipped_symlink": "symlink",
  "status.skipped_mount": "outro volume",
  "status.duplicate_hardlink": "hard link",
  "status.complete": "concluído",

  // Relative dates
  "time.today": "hoje",
  "time.oneDayAgo": "há 1 dia",
  "time.daysAgo": "há {count} dias",
  "time.justNow": "agora",

  // Quarantine errors
  "qerr.destExists":
    "Não foi possível restaurar: o caminho de destino já existe no disco. Nada foi sobrescrito e o item continua seguro na quarentena.",
  "qerr.crossDevice":
    "A quarentena exige que o item esteja no mesmo volume do usuário. Movimentações entre volumes diferentes não são suportadas.",
  "qerr.notEligible": "Caminho não elegível para quarentena pela política de segurança ({raw}).",
  "qerr.notFound": "Item não encontrado no manifesto da quarentena.",
  "qerr.outsideRoot": "Operação bloqueada: caminho fora do diretório da quarentena.",
  "qerr.fallback": "Erro inesperado ao executar operação na quarentena.",

  // Critical warnings
  "warn.docker.title": "Disco virtual do Docker — não apague manualmente",
  "warn.docker.reason":
    "Contém toda a imagem do disco virtual do Docker Desktop (imagens, containers, volumes e configurações internas). Remover este item manualmente apaga todo o seu ambiente local do Docker.",
  "warn.docker.safe":
    "Inspecione o uso com `docker system df` e faça a limpeza pelo Docker Desktop ou com comandos somente para cópia (`docker builder prune`, `docker system prune`).",
  "warn.orbstack.title": "Disco virtual esparso do OrbStack (data.img) — não apague manualmente",
  "warn.orbstack.reason":
    "O OrbStack usa um disco virtual esparso APFS com limite lógico aparente de ~8 TB para crescer sob demanda. Apenas os blocos alocados consomem SSD real; apagar `data.img` destrói containers e máquinas Linux.",
  "warn.orbstack.safe":
    "Compare Limite lógico vs. Blocos alocados aqui e limpe via `docker system df`, `orb status`, `docker builder prune` ou `docker system prune`.",
  "warn.orbstack_mount.title": "Mount virtual do OrbStack (0 B de uso local em disco)",
  "warn.orbstack_mount.reason":
    "`~/OrbStack` é um ponto de montagem virtual ao vivo para acessar containers e máquinas Linux no Finder. Ocupa 0 bytes reais no SSD e não é percorrido; o espaço real fica em `data.img` do OrbStack.",
  "warn.orbstack_mount.safe":
    "Inspecione os blocos alocados reais em `~/Library/Group Containers/HUAQ24HBR6.dev.orbstack` ou execute `orb status` no Terminal.",
  "warn.colima.title": "Disco virtual Colima / Lima (diffdisk) — não apague manualmente",
  "warn.colima.reason":
    "Colima e Lima armazenam o estado da VM em imagens esparsas `diffdisk` que crescem sob demanda e não encolhem automaticamente após limpeza interna. Apagar `diffdisk` diretamente corrompe a VM.",
  "warn.colima.safe":
    "Inspecione com `colima status` / `limactl list`, limpe containers via `docker system prune` ou recrie uma VM limpa com `colima delete`.",
  "warn.xcode_derived.title": "Xcode DerivedData — detalhamento guiado somente leitura",
  "warn.xcode_derived.reason":
    "Armazena artefatos intermediários de build e índices do Xcode. A quarentena direta fica desabilitada aqui para não interferir em builds ativos do Xcode.",
  "warn.xcode_derived.safe":
    "Inspecione o tamanho por projeto com `du -sh ~/Library/Developer/Xcode/DerivedData/*` ou limpe manualmente no Xcode / Terminal com o Xcode fechado.",
  "warn.xcode_simulators.title": "Xcode CoreSimulator — gerencie via xcrun simctl",
  "warn.xcode_simulators.reason":
    "Contém dispositivos e runtimes de simuladores gerenciados pelo Xcode. Apagar arquivos manualmente pode deixar metadados corrompidos.",
  "warn.xcode_simulators.safe":
    "Inspecione e limpe dispositivos/runtimes não utilizados com comandos `xcrun simctl` apenas para cópia (ex.: `xcrun simctl delete unavailable`).",
  "warn.bun_cache.title": "Cache do Bun — evite `bun pm cache rm`",
  "warn.bun_cache.reason":
    "Executar `bun pm cache rm` ou apagar arquivos diretamente quebra `<cache>/links/` usados por links globais e workspaces do Bun.",
  "warn.bun_cache.safe":
    "Simule com `bun pm cache prune --dry-run` e limpe por idade com `bun pm cache prune --max-age 30`.",
  "warn.worktree_dirty.title": "Git worktree suja — alterações não commitadas protegidas",
  "warn.worktree_dirty.reason":
    "O `git status --porcelain` (somente leitura) detectou alterações não commitadas ou arquivos não rastreados nesta worktree. Comandos de remoção e quarentena ficam bloqueados.",
  "warn.worktree_dirty.safe":
    "Revise e faça commit ou stash das alterações dentro desta worktree primeiro.",
  "warn.worktree_unknown.title": "Status da git worktree não verificado (somente leitura)",
  "warn.worktree_unknown.reason":
    "O DiskLedger não conseguiu confirmar se esta worktree está limpa (`git status` indisponível ou timeout), mantendo qualquer sugestão de remoção bloqueada.",
  "warn.worktree_unknown.safe":
    "Verifique `git status` manualmente no Terminal antes de qualquer limpeza.",
  "warn.worktree_clean.title": "Git worktree limpa de agente de código",
  "warn.worktree_clean.reason":
    "Confirmada limpa via `git status --porcelain` (somente leitura). A quarentena direta é bloqueada pois worktrees compartilham metadados com o repositório `.git` principal.",
  "warn.worktree_clean.safe":
    "Revise `git worktree list` e copie `git worktree remove` para desconectá-la com segurança via Git.",
  "warn.pkg_store.title": "Package store moderno — use a CLI nativa com --dry-run / prune",
  "warn.pkg_store.reason":
    "Stores gerenciados por uv, pnpm, Cargo, Go, Playwright ou Homebrew dependem de hardlinks internos, índices ou árvores de módulos somente leitura.",
  "warn.pkg_store.safe":
    "Use os comandos oficiais `--dry-run` e `prune`/`clean` somente para cópia abaixo em vez de mover arquivos diretamente.",
  "warn.vm.title": "Disco virtual — não apague manualmente",
  "warn.vm.reason":
    "Este arquivo representa o disco inteiro de uma máquina virtual. Removê-lo diretamente destrói o sistema e os dados da VM.",
  "warn.vm.safe": "Gerencie ou exclua a VM pelo gerenciador de virtualização correspondente.",
  "warn.system.title": "Área crítica do macOS — não remover",
  "warn.system.reason":
    "Armazena arquivos essenciais do sistema operacional ou memória virtual (swap/sleepimage). Alterar ou apagar pode corromper o sistema.",
  "warn.git.title": "Histórico Git (.git) — não remover",
  "warn.git.reason":
    "Guarda todo o histórico de commits, branches e objetos locais do repositório. Remover corrompe o controle de versão deste projeto.",
  "warn.backups.title": "Backup protegido — não apague manualmente",
  "warn.backups.reason":
    "Contém snapshots ou arquivos de backup. Apagar manualmente pode invalidar restaurações anteriores.",
  "warn.backups.safe": "Ajuste a retenção ou apague snapshots antigos pelo próprio app de backup.",
  "warn.hf_hub.title": "Cache Hugging Face Hub — nunca coloque em quarentena parcial",
  "warn.hf_hub.reason":
    "O Hugging Face armazena pesos em blobs endereçados por hash ligados por symlinks relativos em snapshots/. Colocar subpastas ou arquivos individuais em quarentena corrompe o layout do cache.",
  "warn.hf_hub.safe":
    "Inspecione e simule a limpeza no Terminal com `hf cache ls` e `hf cache rm --dry-run`.",
  "warn.ollama_override.title": "Override de diretório do Ollama detectado (launchctl setenv)",
  "warn.ollama_override.reason":
    "O app GUI do Ollama no macOS lê OLLAMA_MODELS via launchd (`launchctl setenv OLLAMA_MODELS <dir>`), e não pelo shell. Confirme com `launchctl getenv OLLAMA_MODELS` para garantir que `ollama rm` no Terminal aponte para a mesma pasta.",
  "warn.ollama_override.safe":
    "Liste modelos com `ollama list` e remova manualmente com `ollama rm <model>`.",
  "warn.ollama_gui.title": "Atenção ao Ollama GUI no macOS (launchctl setenv)",
  "warn.ollama_gui.reason":
    "Se o Ollama GUI usa um diretório customizado de modelos no macOS, o override é aplicado via `launchctl setenv OLLAMA_MODELS <dir>`. Confira o diretório ativo antes de remover modelos.",
  "warn.ollama_gui.safe":
    "Liste modelos com `ollama list` e remova manualmente com `ollama rm <model>`.",

  // Backend classify HintKeys
  "hint.ai_ollama":
    "Inspecione modelos Ollama com ollama list / ollama rm; verifique launchctl setenv OLLAMA_MODELS se o Ollama GUI usa diretório customizado",
  "hint.ai_ollama_override":
    "Diretório customizado OLLAMA_MODELS detectado; verifique launchctl setenv OLLAMA_MODELS no Ollama GUI e gerencie modelos com ollama rm",
  "hint.ai_huggingface":
    "Inspecione o cache Hugging Face / MLX com hf cache ls; nunca coloque em quarentena parcial dentro de hub (quebra blobs/symlinks)",
  "hint.ai_lmstudio": "Inspecione modelos locais no LM Studio (somente leitura)",
  "hint.ai_pytorch":
    "Inspecione caches locais de PyTorch/MLX (somente leitura; modelos MLX também compartilham o Hugging Face Hub)",
  "hint.gradle_wrapper": "Revisar versões baixadas do Gradle",
  "hint.gradle_caches": "Inspecionar caches de build e dependências",
  "hint.npm_npx": "Revisar pacotes instalados pelo npx",
  "hint.npm_cacache": "Inspecionar cache de pacotes npm",
  "hint.yarn": "Inspecionar pacotes e versões do Yarn",
  "hint.nvm": "Revisar versões instaladas do Node",
  "hint.pub_cache": "Inspecionar pacotes Dart",
  "hint.dart_server": "Inspecionar dados de análise Dart",
  "hint.local_tools": "Inspecionar ferramentas e ambientes locais",
  "hint.docker_disk":
    "Inspecione imagens e cache do Docker com docker system df; nunca apague Docker.raw manualmente",
  "hint.orbstack_disk":
    "Disco virtual esparso do OrbStack (data.img): limite lógico aparente de ~8 TB não é uso físico; confira os blocos alocados",
  "hint.orbstack_mount":
    "~/OrbStack é um mount virtual de 0 bytes (não ocupa disco local); o uso real fica em data.img do OrbStack",
  "hint.colima_disk":
    "Disco de VM Colima/Lima (diffdisk): imagens esparsas não encolhem sozinhas; limpe dentro da VM ou recrie via colima delete",
  "hint.lima_disk":
    "Disco virtual de VM Lima (diffdisk): gerencie ou remova a VM via limactl em vez de apagar o disco diretamente",
  "hint.virtual_disk": "Revisar imagens e cache no Docker",
  "hint.simulators": "Revisar dispositivos indisponíveis do simulador Xcode via xcrun simctl",
  "hint.simulators_runtimes": "Revisar runtimes não utilizados do simulador Xcode via xcrun simctl",
  "hint.xcode_derived_data":
    "Cache de build Xcode DerivedData; inspecione projetos ou limpe via comando somente para cópia",
  "hint.pkg_uv":
    "Cache Python do uv: inspecione o tamanho e limpe entradas não referenciadas com uv cache prune",
  "hint.pkg_pnpm":
    "Store global do pnpm: remova pacotes não referenciados com segurança via pnpm store prune",
  "hint.pkg_bun":
    "Cache do Bun: use bun pm cache prune --dry-run / --max-age; evite bun pm cache rm (quebra <cache>/links/)",
  "hint.pkg_cargo":
    "Cache do Cargo (CARGO_HOME): inspecione registry/git antes de limpar",
  "hint.pkg_cargo_target":
    "Diretório target/ de build Rust (Cargo): simule a limpeza com cargo clean --dry-run",
  "hint.pkg_go_cache": "Cache de build do Go (GOCACHE): simule a limpeza com go clean -n -cache",
  "hint.pkg_go_modcache":
    "Cache de módulos do Go (GOMODCACHE): árvore somente leitura; simule com go clean -n -modcache",
  "hint.pkg_playwright":
    "Cache de navegadores Playwright (ms-playwright): revise versões instaladas antes de remover",
  "hint.pkg_homebrew":
    "Cache de downloads do Homebrew: simule a limpeza com brew cleanup --dry-run",
  "hint.worktree_clean":
    "Git worktree limpa (verificada via git status); inspecione e remova via git worktree remove somente cópia",
  "hint.worktree_dirty":
    "Git worktree suja com alterações não commitadas — protegida somente leitura; nunca remova antes de commitar ou fazer stash",
  "hint.worktree_unknown":
    "Status da git worktree não pôde ser verificado — protegida somente leitura (fail-closed)",
  "hint.cache_artifacts": "Inspecionar pacotes em cache e artefatos de build",
  "hint.developer_tools": "Revisar SDKs e artefatos de build",
  "hint.applications": "Revisar aplicativos que você não usa mais",
  "hint.personal_files": "Revisar antes de arquivar fora do volume",
  "hint.possible_dump": "Verificar se o debug ainda precisa deste dump",
  "hint.backups": "Revisar retenção no aplicativo de backup",
  "hint.keep_protected": "Manter; não é candidato a limpeza",
  "hint.open_area": "Abra esta área para identificar o conteúdo",

  // History / Scan Diff
  "history.aria": "Histórico local de varreduras e comparação antes vs depois",
  "history.title": "Histórico & Diff de Varreduras",
  "history.subtitle":
    "Últimas {max} varreduras concluídas salvas localmente em JSON v1 redigido (sem nuvem e sem daemon em background).",
  "history.btnRefresh": "Atualizar",
  "history.btnClose": "Fechar",
  "history.emptyTitle": "Nenhuma varredura salva ainda.",
  "history.emptySub":
    "Execute uma varredura completa para salvar sua primeira referência local. Depois de limpar via Quarentena ou comandos guiados, rode outra varredura para confirmar o espaço recuperado.",
  "history.btnStartScan": "Iniciar primeira varredura",
  "history.singleTitle": "1 varredura salva — rode mais uma para comparar.",
  "history.singleSub":
    "Após mover itens para a Quarentena ou executar comandos guiados, inicie uma nova varredura para ver quais pastas cresceram ou encolheram.",
  "history.singleMeta": "Salva em {when} · {free} livres · {count} área(s)",
  "history.btnNewScan": "Rodar nova varredura",
  "history.beforeLabel": "Antes",
  "history.afterLabel": "Depois",
  "history.optionLabel": "{when} · {free} livres · {count} itens",
  "history.sameScanWarn": "Selecione duas varreduras diferentes para comparar variações de espaço.",
  "history.loading": "Comparando varreduras…",
  "history.cardVolumeFree": "Espaço livre no volume (Δ)",
  "history.cardVolumeSub": "{before} → {after}",
  "history.cardMeasured": "Áreas medidas (Δ)",
  "history.cardMeasuredSub": "{before} → {after}",
  "history.cardQuarantine": "Quarentena (Δ)",
  "history.cardQuarantineSub": "{before} → {after}",
  "history.filterAria": "Filtrar itens do diff por tipo de mudança",
  "history.filterChanged": "Alteradas ({count})",
  "history.filterShrank": "Encolheram ({count})",
  "history.filterGrew": "Cresceram ({count})",
  "history.filterAddedRemoved": "Novas / Removidas ({count})",
  "history.filterAll": "Todas ({count})",
  "history.colPath": "Caminho",
  "history.colBefore": "Antes",
  "history.colAfter": "Depois",
  "history.colDelta": "Delta",
  "history.noDiffItems": "Nenhuma variação de tamanho detectada entre estas duas varreduras.",
  "history.noFilterMatches": "Nenhum item corresponde a este filtro.",
  "history.statusShrank": "encolheu",
  "history.statusGrew": "cresceu",
  "history.statusAdded": "nova",
  "history.statusRemoved": "removida",
  "history.statusUnchanged": "igual",
  "history.statusUnmeasured": "não medida",
  "history.sourceDumps": "dump .hprof"
};
