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

export function parseInlineCode(text: string): Array<{ text: string; code: boolean }> {
  if (!text) return [];
  const parts: Array<{ text: string; code: boolean }> = [];
  const re = /`([^`]+)`/g;
  let lastIndex = 0;
  let match: RegExpExecArray | null;
  while ((match = re.exec(text)) !== null) {
    if (match.index > lastIndex) {
      parts.push({ text: text.slice(lastIndex, match.index), code: false });
    }
    parts.push({ text: match[1], code: true });
    lastIndex = match.index + match[0].length;
  }
  if (lastIndex < text.length) {
    parts.push({ text: text.slice(lastIndex), code: false });
  }
  return parts;
}
