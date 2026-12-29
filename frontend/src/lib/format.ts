import { catalogs, translate, type MessageKey } from "./i18n";
import type { Locale, Observation, ObservationStatus } from "./types";

const BINARY_UNITS = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"] as const;

export function formatBinaryBytes(
  bytes: number | null | undefined,
  locale: Locale = "pt-BR"
): string {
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
  const formatted = locale === "pt-BR" ? value.toFixed(1).replace(".", ",") : value.toFixed(1);
  return `${formatted} ${BINARY_UNITS[unitIndex]}`;
}

export function hasSharedApfsBlocks(
  obs: Pick<Observation, "allocatedBytes" | "privateBytes">
): boolean {
  return (
    obs.allocatedBytes != null &&
    obs.privateBytes != null &&
    obs.allocatedBytes > 0 &&
    obs.privateBytes >= 0 &&
    obs.privateBytes < obs.allocatedBytes
  );
}

export function sharedApfsBytes(
  obs: Pick<Observation, "allocatedBytes" | "privateBytes">
): number {
  if (!hasSharedApfsBlocks(obs)) {
    return 0;
  }
  return (obs.allocatedBytes ?? 0) - (obs.privateBytes ?? 0);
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

const CATEGORY_KEYS: Record<string, MessageKey> = {
  virtual_disk: "cat.virtual_disk",
  simulators: "cat.simulators",
  ai_models: "cat.ai_models",
  developer_tools: "cat.developer_tools",
  cache_location: "cat.cache_location",
  development_artifacts: "cat.development_artifacts",
  possible_dump: "cat.possible_dump",
  applications: "cat.applications",
  personal_files: "cat.personal_files",
  backups: "cat.backups",
  repository_metadata: "cat.repository_metadata",
  system: "cat.system",
  unknown: "cat.unknown"
};

export function formatCategoryLabel(category: string, locale: Locale = "pt-BR"): string {
  return translate(locale, CATEGORY_KEYS[category] ?? "cat.unknown");
}

const RISK_KEYS: Record<string, MessageKey> = {
  high: "risk.high",
  medium: "risk.medium",
  low: "risk.low"
};

export function formatRiskLabel(risk: string, locale: Locale = "pt-BR"): string {
  const key = RISK_KEYS[risk];
  return key ? translate(locale, key) : risk || "—";
}

const MODE_KEYS: Record<string, MessageKey> = {
  quarantine: "mode.quarantine",
  guided: "mode.guided",
  readonly: "mode.readonly"
};

export function formatActionModeLabel(mode: string, locale: Locale = "pt-BR"): string {
  const key = MODE_KEYS[mode];
  return key ? translate(locale, key) : mode || "—";
}

const STATUS_KEYS: Record<ObservationStatus, MessageKey> = {
  timeout: "status.timeout",
  permission_denied: "status.permission_denied",
  not_scanned: "status.not_scanned",
  cancelled: "status.cancelled",
  partial: "status.partial",
  skipped_symlink: "status.skipped_symlink",
  skipped_mount: "status.skipped_mount",
  duplicate_hardlink: "status.duplicate_hardlink",
  complete: "status.complete"
};

export function formatStatusShort(status: ObservationStatus, locale: Locale = "pt-BR"): string {
  return translate(locale, STATUS_KEYS[status] ?? "status.complete");
}

export function formatObservationHint(
  obs: Pick<Observation, "hint" | "hintKey">,
  locale: Locale = "pt-BR"
): string {
  if (obs.hintKey && Object.hasOwn(catalogs["en-US"], obs.hintKey)) {
    return translate(locale, obs.hintKey as MessageKey);
  }
  return obs.hint || "";
}

export function formatAgeDays(
  modTimeUnix: number,
  nowMs: number = Date.now(),
  locale: Locale = "pt-BR"
): string {
  if (!Number.isFinite(modTimeUnix) || modTimeUnix <= 0) {
    return "";
  }
  const diffDays = Math.floor((nowMs - modTimeUnix * 1000) / (1000 * 60 * 60 * 24));
  if (diffDays <= 0) return translate(locale, "time.today");
  if (diffDays === 1) return translate(locale, "time.oneDayAgo");
  return translate(locale, "time.daysAgo", { count: diffDays });
}

export function formatStagedAt(
  isoString: string,
  nowMs: number = Date.now(),
  locale: Locale = "pt-BR"
): string {
  if (!isoString) return "—";
  const parsed = Date.parse(isoString);
  if (Number.isNaN(parsed)) return isoString;
  const diffSec = Math.floor((nowMs - parsed) / 1000);
  if (diffSec >= 0 && diffSec < 60) {
    return translate(locale, "time.justNow");
  }
  try {
    return new Intl.DateTimeFormat(locale, {
      day: "2-digit",
      month: "2-digit",
      hour: "2-digit",
      minute: "2-digit"
    }).format(new Date(parsed));
  } catch {
    return isoString;
  }
}

export function formatSnapshotDate(unixSeconds: number, locale: Locale = "pt-BR"): string {
  if (!Number.isFinite(unixSeconds) || unixSeconds <= 0) {
    return "";
  }
  return new Intl.DateTimeFormat(locale, {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit"
  }).format(new Date(unixSeconds * 1000));
}

export function formatElapsed(ms: number, locale: Locale = "pt-BR"): string {
  if (!Number.isFinite(ms) || ms < 0) return "0 ms";
  if (ms < 1000) return `${Math.round(ms)} ms`;
  const sec = (ms / 1000).toFixed(1);
  return `${locale === "pt-BR" ? sec.replace(".", ",") : sec} s`;
}

export function formatQuarantineError(err: unknown, locale: Locale = "pt-BR"): string {
  const raw = err instanceof Error ? err.message : String(err ?? "");
  const lower = raw.toLowerCase();

  if (lower.includes("restore destination already exists")) {
    return translate(locale, "qerr.destExists");
  }
  if (lower.includes("cross-device move")) {
    return translate(locale, "qerr.crossDevice");
  }
  if (lower.includes("not eligible for quarantine")) {
    return translate(locale, "qerr.notEligible", { raw });
  }
  if (lower.includes("quarantine entry not found")) {
    return translate(locale, "qerr.notFound");
  }
  if (lower.includes("outside quarantine root")) {
    return translate(locale, "qerr.outsideRoot");
  }
  return raw || translate(locale, "qerr.fallback");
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

export function filterByMinAgeDays(
  measured: Observation[],
  minAgeDays: number,
  nowMs: number = Date.now()
): { visible: Observation[]; hiddenCount: number } {
  if (!Number.isFinite(minAgeDays) || minAgeDays <= 0) {
    return { visible: measured, hiddenCount: 0 };
  }
  const thresholdMs = minAgeDays * 24 * 60 * 60 * 1000;
  const visible: Observation[] = [];
  let hiddenCount = 0;
  for (const item of measured) {
    if (!Number.isFinite(item.modTimeUnix) || item.modTimeUnix <= 0) {
      hiddenCount++;
      continue;
    }
    const ageMs = nowMs - item.modTimeUnix * 1000;
    if (ageMs < thresholdMs) {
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

export function isVirtualDiskItem(
  obs: Pick<Observation, "category" | "kind" | "hintKey">
): boolean {
  return (
    obs.category === "virtual_disk" &&
    obs.kind !== "mount" &&
    obs.hintKey !== "hint.orbstack_mount"
  );
}

export function isMeaningfullySparse(
  obs: Pick<Observation, "logicalBytes" | "allocatedBytes">,
  locale: Locale = "pt-BR"
): boolean {
  if (
    obs.logicalBytes == null ||
    obs.allocatedBytes == null ||
    obs.logicalBytes <= obs.allocatedBytes
  ) {
    return false;
  }
  return (
    formatBinaryBytes(obs.logicalBytes, locale) !== formatBinaryBytes(obs.allocatedBytes, locale)
  );
}

export function isCriticalProtected(obs: Observation): boolean {
  if (obs.eligible) return false;
  if (obs.kind === "mount" || obs.hintKey === "hint.orbstack_mount") return false;
  return (
    obs.category === "virtual_disk" ||
    obs.category === "system" ||
    obs.category === "repository_metadata" ||
    obs.category === "backups"
  );
}

export function getCriticalWarning(
  obs: Observation,
  locale: Locale = "pt-BR"
): CriticalWarning | null {
  if (!isCriticalProtected(obs)) return null;

  const lowerPath = obs.path.toLowerCase();
  if (
    obs.hintKey === "hint.docker_disk" ||
    lowerPath.endsWith("/docker.raw") ||
    lowerPath.includes("/com.docker.docker")
  ) {
    return {
      title: translate(locale, "warn.docker.title"),
      reason: translate(locale, "warn.docker.reason"),
      safeAlternative: translate(locale, "warn.docker.safe")
    };
  }

  if (
    obs.hintKey === "hint.orbstack_disk" ||
    lowerPath.includes("huaq24hbr6.dev.orbstack") ||
    lowerPath.includes("group.dev.orbstack") ||
    lowerPath.includes("/.orbstack") ||
    lowerPath.endsWith("/orbstack.img") ||
    lowerPath.endsWith("/data.img.raw")
  ) {
    return {
      title: translate(locale, "warn.orbstack.title"),
      reason: translate(locale, "warn.orbstack.reason"),
      safeAlternative: translate(locale, "warn.orbstack.safe")
    };
  }

  if (
    obs.hintKey === "hint.colima_disk" ||
    obs.hintKey === "hint.lima_disk" ||
    lowerPath.includes("/.colima") ||
    lowerPath.includes("/.lima") ||
    lowerPath.endsWith("/diffdisk")
  ) {
    return {
      title: translate(locale, "warn.colima.title"),
      reason: translate(locale, "warn.colima.reason"),
      safeAlternative: translate(locale, "warn.colima.safe")
    };
  }

  if (obs.category === "virtual_disk") {
    return {
      title: translate(locale, "warn.vm.title"),
      reason: translate(locale, "warn.vm.reason"),
      safeAlternative: translate(locale, "warn.vm.safe")
    };
  }

  if (obs.category === "system") {
    return {
      title: translate(locale, "warn.system.title"),
      reason: translate(locale, "warn.system.reason")
    };
  }

  if (obs.category === "repository_metadata") {
    return {
      title: translate(locale, "warn.git.title"),
      reason: translate(locale, "warn.git.reason")
    };
  }

  if (obs.category === "backups") {
    return {
      title: translate(locale, "warn.backups.title"),
      reason: translate(locale, "warn.backups.reason"),
      safeAlternative: translate(locale, "warn.backups.safe")
    };
  }

  return null;
}

export interface RuntimeNotice {
  severity: "info" | "warn" | "danger";
  title: string;
  reason: string;
  safeAlternative: string;
}

export function getRuntimeNotice(
  obs: Pick<Observation, "category" | "kind" | "hintKey" | "path">,
  locale: Locale = "pt-BR"
): RuntimeNotice | null {
  const lowerPath = obs.path.toLowerCase();

  if (
    obs.hintKey === "hint.orbstack_mount" ||
    (obs.kind === "mount" && lowerPath.endsWith("/orbstack"))
  ) {
    return {
      severity: "warn",
      title: translate(locale, "warn.orbstack_mount.title"),
      reason: translate(locale, "warn.orbstack_mount.reason"),
      safeAlternative: translate(locale, "warn.orbstack_mount.safe")
    };
  }

  if (obs.hintKey === "hint.pkg_bun" || lowerPath.includes("/.bun/install/cache")) {
    return {
      severity: "danger",
      title: translate(locale, "warn.bun_cache.title"),
      reason: translate(locale, "warn.bun_cache.reason"),
      safeAlternative: translate(locale, "warn.bun_cache.safe")
    };
  }

  if (obs.hintKey === "hint.worktree_dirty") {
    return {
      severity: "danger",
      title: translate(locale, "warn.worktree_dirty.title"),
      reason: translate(locale, "warn.worktree_dirty.reason"),
      safeAlternative: translate(locale, "warn.worktree_dirty.safe")
    };
  }

  if (obs.hintKey === "hint.worktree_unknown") {
    return {
      severity: "warn",
      title: translate(locale, "warn.worktree_unknown.title"),
      reason: translate(locale, "warn.worktree_unknown.reason"),
      safeAlternative: translate(locale, "warn.worktree_unknown.safe")
    };
  }

  if (obs.hintKey === "hint.worktree_clean") {
    return {
      severity: "info",
      title: translate(locale, "warn.worktree_clean.title"),
      reason: translate(locale, "warn.worktree_clean.reason"),
      safeAlternative: translate(locale, "warn.worktree_clean.safe")
    };
  }

  if (
    obs.hintKey === "hint.pkg_uv" ||
    obs.hintKey === "hint.pkg_pnpm" ||
    obs.hintKey === "hint.pkg_cargo" ||
    obs.hintKey === "hint.pkg_cargo_target" ||
    obs.hintKey === "hint.pkg_go_cache" ||
    obs.hintKey === "hint.pkg_go_modcache" ||
    obs.hintKey === "hint.pkg_playwright" ||
    obs.hintKey === "hint.pkg_homebrew"
  ) {
    return {
      severity: "info",
      title: translate(locale, "warn.pkg_store.title"),
      reason: translate(locale, "warn.pkg_store.reason"),
      safeAlternative: translate(locale, "warn.pkg_store.safe")
    };
  }

  if (
    obs.hintKey === "hint.xcode_derived_data" ||
    lowerPath.includes("/library/developer/xcode/deriveddata")
  ) {
    return {
      severity: "info",
      title: translate(locale, "warn.xcode_derived.title"),
      reason: translate(locale, "warn.xcode_derived.reason"),
      safeAlternative: translate(locale, "warn.xcode_derived.safe")
    };
  }

  if (
    obs.category === "simulators" ||
    obs.hintKey === "hint.simulators" ||
    obs.hintKey === "hint.simulators_runtimes"
  ) {
    return {
      severity: "info",
      title: translate(locale, "warn.xcode_simulators.title"),
      reason: translate(locale, "warn.xcode_simulators.reason"),
      safeAlternative: translate(locale, "warn.xcode_simulators.safe")
    };
  }

  return null;
}

export interface AiModelNotice {
  severity: "danger" | "warn";
  title: string;
  reason: string;
  safeAlternative: string;
}

export function getGuidedCommands(
  obs: Pick<Observation, "guidedCommand" | "guidedCommands">
): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  const list = Array.isArray(obs.guidedCommands) && obs.guidedCommands.length > 0
    ? obs.guidedCommands
    : obs.guidedCommand
      ? [obs.guidedCommand]
      : [];
  for (const raw of list) {
    const cmd = raw.trim();
    if (cmd && !seen.has(cmd)) {
      seen.add(cmd);
      out.push(cmd);
    }
  }
  return out;
}

export function getAiModelNotice(
  obs: Pick<Observation, "category" | "hintKey" | "path">,
  locale: Locale = "pt-BR"
): AiModelNotice | null {
  if (obs.category !== "ai_models") return null;

  const lowerPath = obs.path.toLowerCase();
  if (
    obs.hintKey === "hint.ai_huggingface" ||
    lowerPath.includes("/huggingface/hub") ||
    lowerPath.endsWith("/huggingface")
  ) {
    return {
      severity: "danger",
      title: translate(locale, "warn.hf_hub.title"),
      reason: translate(locale, "warn.hf_hub.reason"),
      safeAlternative: translate(locale, "warn.hf_hub.safe")
    };
  }

  if (obs.hintKey === "hint.ai_ollama_override") {
    return {
      severity: "warn",
      title: translate(locale, "warn.ollama_override.title"),
      reason: translate(locale, "warn.ollama_override.reason"),
      safeAlternative: translate(locale, "warn.ollama_override.safe")
    };
  }

  if (obs.hintKey === "hint.ai_ollama" || lowerPath.includes("/.ollama/models")) {
    return {
      severity: "warn",
      title: translate(locale, "warn.ollama_gui.title"),
      reason: translate(locale, "warn.ollama_gui.reason"),
      safeAlternative: translate(locale, "warn.ollama_gui.safe")
    };
  }

  return null;
}
