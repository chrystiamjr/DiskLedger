import type { Observation, ObservationStatus } from "./types";

const BINARY_UNITS = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"] as const;

export function formatBinaryBytes(bytes: number | null | undefined): string {
  if (bytes == null || !Number.isFinite(bytes) || bytes < 0) {
    return "—";
  }
  if (bytes < 1024) {
    return `${Math.round(bytes)} B`;
  }
  let value = bytes;
  let unitIndex = 0;
  while (value >= 1024 && unitIndex < BINARY_UNITS.length - 1) {
    value /= 1024;
    unitIndex++;
  }
  return `${value.toFixed(1).replace(".", ",")} ${BINARY_UNITS[unitIndex]}`;
}

export function shortenHomePath(path: string, homeDir?: string): string {
  if (!path || !homeDir) {
    return path;
  }
  const cleanHome = homeDir.length > 1 ? homeDir.replace(/\/+$/, "") : homeDir;
  if (!cleanHome || cleanHome === "/") {
    return path;
  }
  if (path === cleanHome) {
    return "~";
  }
  if (path.startsWith(`${cleanHome}/`)) {
    return `~${path.slice(cleanHome.length)}`;
  }
  return path;
}

export function inferHomeDirFromObservation(obs: Observation): string {
  if (!obs.path || !obs.displayPath) {
    return "";
  }
  if (obs.displayPath === "~") {
    return obs.path;
  }
  if (obs.displayPath.startsWith("~/")) {
    const suffix = obs.displayPath.slice(1);
    if (obs.path.endsWith(suffix)) {
      return obs.path.slice(0, obs.path.length - suffix.length);
    }
  }
  return "";
}

export function isAttentionStatus(status: ObservationStatus): boolean {
  return (
    status === "timeout" ||
    status === "permission_denied" ||
    status === "not_scanned" ||
    status === "cancelled"
  );
}

export function compareObservations(a: Observation, b: Observation): number {
  if (a.reviewPriority !== b.reviewPriority) {
    return a.reviewPriority - b.reviewPriority;
  }
  const aBytes = a.allocatedBytes ?? -1;
  const bBytes = b.allocatedBytes ?? -1;
  if (aBytes !== bBytes) {
    return bBytes - aBytes;
  }
  return a.path.localeCompare(b.path);
}

export function upsertAndSortObservations(
  current: Observation[],
  incoming: Observation
): Observation[] {
  const next = current.filter((item) => item.path !== incoming.path);
  next.push(incoming);
  next.sort(compareObservations);
  return next;
}

function attentionRank(status: ObservationStatus): number {
  switch (status) {
    case "timeout":
      return 0;
    case "permission_denied":
      return 1;
    case "not_scanned":
      return 2;
    case "cancelled":
      return 3;
    default:
      return 4;
  }
}

export function splitObservations(items: Observation[]): {
  measured: Observation[];
  attention: Observation[];
} {
  const measured: Observation[] = [];
  const attention: Observation[] = [];

  for (const item of items) {
    if (isAttentionStatus(item.status)) {
      attention.push(item);
    } else {
      measured.push(item);
    }
  }

  measured.sort(compareObservations);
  attention.sort((a, b) => {
    const rankDiff = attentionRank(a.status) - attentionRank(b.status);
    if (rankDiff !== 0) return rankDiff;
    return a.path.localeCompare(b.path);
  });

  return { measured, attention };
}

export function formatVolumeUsedPercent(usedBytes: number, totalBytes: number): number {
  if (!Number.isFinite(totalBytes) || totalBytes <= 0 || !Number.isFinite(usedBytes)) {
    return 0;
  }
  return Math.min(100, Math.max(0, Math.round((usedBytes / totalBytes) * 100)));
}

export function formatCategoryLabel(category: string): string {
  switch (category) {
    case "virtual_disk":
      return "Disco virtual";
    case "simulators":
      return "Simuladores Xcode";
    case "developer_tools":
      return "Ferramentas de desenvolvimento";
    case "cache_location":
      return "Cache";
    case "development_artifacts":
      return "Artefatos de build";
    case "possible_dump":
      return "Dump .hprof";
    case "applications":
      return "Aplicativos";
    case "personal_files":
      return "Arquivos pessoais";
    case "backups":
      return "Backups";
    case "repository_metadata":
      return "Metadados de repositório (.git)";
    case "system":
      return "Sistema";
    case "unknown":
    default:
      return "Área de armazenamento";
  }
}

export function formatRiskLabel(risk: string): string {
  switch (risk) {
    case "high":
      return "Alto";
    case "medium":
      return "Médio";
    case "low":
      return "Baixo";
    default:
      return risk || "—";
  }
}

export function formatActionModeLabel(mode: string): string {
  switch (mode) {
    case "quarantine":
      return "Quarentena";
    case "guided":
      return "Guiado";
    case "readonly":
      return "Somente leitura";
    default:
      return mode || "—";
  }
}

export function formatStatusShort(status: ObservationStatus): string {
  switch (status) {
    case "timeout":
      return "timeout";
    case "permission_denied":
      return "sem permissão";
    case "not_scanned":
      return "não escaneado";
    case "cancelled":
      return "cancelado";
    case "partial":
      return "parcial";
    case "skipped_symlink":
      return "symlink";
    case "skipped_mount":
      return "outro volume";
    case "duplicate_hardlink":
      return "hard link";
    case "complete":
    default:
      return "concluído";
  }
}

export function formatAgeDays(modTimeUnix: number, nowMs: number = Date.now()): string {
  if (!Number.isFinite(modTimeUnix) || modTimeUnix <= 0) {
    return "";
  }
  const diffDays = Math.floor((nowMs - modTimeUnix * 1000) / (1000 * 60 * 60 * 24));
  if (diffDays <= 0) return "hoje";
  if (diffDays === 1) return "há 1 dia";
  return `há ${diffDays} dias`;
}

export function formatStagedAt(isoString: string, nowMs: number = Date.now()): string {
  if (!isoString) return "—";
  const parsed = Date.parse(isoString);
  if (Number.isNaN(parsed)) return isoString;
  const diffSec = Math.floor((nowMs - parsed) / 1000);
  if (diffSec >= 0 && diffSec < 60) {
    return "agora";
  }
  try {
    return new Intl.DateTimeFormat("pt-BR", {
      day: "2-digit",
      month: "2-digit",
      hour: "2-digit",
      minute: "2-digit"
    }).format(new Date(parsed));
  } catch {
    return isoString;
  }
}

export function formatElapsed(ms: number): string {
  if (!Number.isFinite(ms) || ms < 0) return "0 ms";
  if (ms < 1000) return `${Math.round(ms)} ms`;
  return `${(ms / 1000).toFixed(1).replace(".", ",")} s`;
}

export function formatQuarantineError(err: unknown): string {
  const raw = err instanceof Error ? err.message : String(err ?? "");
  const lower = raw.toLowerCase();

  if (lower.includes("restore destination already exists")) {
    return "Não foi possível restaurar: o caminho de destino já existe no disco. Nada foi sobrescrito e o item continua seguro na quarentena.";
  }
  if (lower.includes("cross-device move")) {
    return "A quarentena exige que o item esteja no mesmo volume do usuário. Movimentações entre volumes diferentes não são suportadas.";
  }
  if (lower.includes("not eligible for quarantine")) {
    return `Caminho não elegível para quarentena pela política de segurança (${raw}).`;
  }
  if (lower.includes("quarantine entry not found")) {
    return "Item não encontrado no manifesto da quarentena.";
  }
  if (lower.includes("outside quarantine root")) {
    return "Operação bloqueada: caminho fora do diretório da quarentena.";
  }
  return raw || "Erro inesperado ao executar operação na quarentena.";
}

function normalizePath(path: string): string {
  if (!path) return "";
  if (path === "/") return "/";
  return path.replace(/\/+$/, "");
}

export function pathsOverlap(a: string, b: string): boolean {
  const cleanA = normalizePath(a);
  const cleanB = normalizePath(b);
  if (!cleanA || !cleanB) return false;
  if (cleanA === cleanB) return true;
  if (cleanA === "/") return cleanB.startsWith("/");
  if (cleanB === "/") return cleanA.startsWith("/");
  return cleanA.startsWith(`${cleanB}/`) || cleanB.startsWith(`${cleanA}/`);
}

export function hasOverlappingPaths(paths: Iterable<string>): boolean {
  const list = Array.from(paths);
  for (let i = 0; i < list.length; i++) {
    for (let j = i + 1; j < list.length; j++) {
      if (pathsOverlap(list[i], list[j])) {
        return true;
      }
    }
  }
  return false;
}

export function toggleNonOverlappingPath(
  current: ReadonlySet<string>,
  path: string,
  checked: boolean
): { next: Set<string>; deselected: string[] } {
  const next = new Set(current);
  if (!checked) {
    next.delete(path);
    return { next, deselected: [] };
  }

  const deselected: string[] = [];
  for (const existing of current) {
    if (existing !== path && pathsOverlap(existing, path)) {
      next.delete(existing);
      deselected.push(existing);
    }
  }
  next.add(path);
  return { next, deselected };
}

export function pruneOverlappingPaths(paths: Iterable<string>): string[] {
  const unique = Array.from(new Set(paths));
  unique.sort((a, b) => {
    const lenDiff = normalizePath(a).length - normalizePath(b).length;
    return lenDiff !== 0 ? lenDiff : a.localeCompare(b);
  });

  const kept: string[] = [];
  for (const candidate of unique) {
    if (!kept.some((existing) => pathsOverlap(existing, candidate))) {
      kept.push(candidate);
    }
  }
  return kept;
}

export function breadcrumbLabel(path: string, homeDir: string): string {
  const clean = normalizePath(path);
  if (!clean || clean === "/") return "/";
  const cleanHome = normalizePath(homeDir);
  if (cleanHome && clean === cleanHome) return "~";
  const idx = clean.lastIndexOf("/");
  return idx >= 0 && idx < clean.length - 1 ? clean.slice(idx + 1) : clean;
}

export function filterByMinDisplayMiB(
  measured: Observation[],
  minDisplayMiB: number
): { visible: Observation[]; hiddenCount: number } {
  if (!Number.isFinite(minDisplayMiB) || minDisplayMiB <= 0) {
    return { visible: measured, hiddenCount: 0 };
  }
  const thresholdBytes = minDisplayMiB * 1024 * 1024;
  const visible: Observation[] = [];
  let hiddenCount = 0;
  for (const item of measured) {
    if (item.allocatedBytes != null && item.allocatedBytes < thresholdBytes) {
      hiddenCount++;
    } else {
      visible.push(item);
    }
  }
  return { visible, hiddenCount };
}

export interface CriticalWarning {
  title: string;
  reason: string;
  safeAlternative?: string;
}

export function isCriticalProtected(obs: Observation): boolean {
  if (obs.eligible) return false;
  return (
    obs.category === "virtual_disk" ||
    obs.category === "system" ||
    obs.category === "repository_metadata" ||
    obs.category === "backups"
  );
}

export function getCriticalWarning(obs: Observation): CriticalWarning | null {
  if (!isCriticalProtected(obs)) return null;

  const lowerPath = obs.path.toLowerCase();
  if (
    lowerPath.endsWith("/docker.raw") ||
    lowerPath.includes("/com.docker.docker")
  ) {
    return {
      title: "Disco virtual do Docker — não apague manualmente",
      reason:
        "Contém toda a imagem do disco virtual do Docker Desktop (imagens, containers, volumes e configurações internas). Remover este item manualmente apaga todo o seu ambiente local do Docker.",
      safeAlternative:
        "Inspecione o uso com `docker system df` e faça a limpeza pelo próprio Docker Desktop ou via CLI do Docker."
    };
  }

  if (obs.category === "virtual_disk") {
    return {
      title: "Disco virtual — não apague manualmente",
      reason:
        "Este arquivo representa o disco inteiro de uma máquina virtual. Removê-lo diretamente destrói o sistema e os dados da VM.",
      safeAlternative: "Gerencie ou exclua a VM pelo gerenciador de virtualização correspondente."
    };
  }

  if (obs.category === "system") {
    return {
      title: "Área crítica do macOS — não remover",
      reason:
        "Armazena arquivos essenciais do sistema operacional ou memória virtual (swap/sleepimage). Alterar ou apagar pode corromper o sistema."
    };
  }

  if (obs.category === "repository_metadata") {
    return {
      title: "Histórico Git (.git) — não remover",
      reason:
        "Guarda todo o histórico de commits, branches e objetos locais do repositório. Remover corrompe o controle de versão deste projeto."
    };
  }

  if (obs.category === "backups") {
    return {
      title: "Backup protegido — não apague manualmente",
      reason:
        "Contém snapshots ou arquivos de backup. Apagar manualmente pode invalidar restaurações anteriores.",
      safeAlternative: "Ajuste a retenção ou apague snapshots antigos pelo próprio app de backup."
    };
  }

  return null;
}
