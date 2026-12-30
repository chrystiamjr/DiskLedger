import { formatAgeDays, formatObservationHint } from "./format";
import { pruneOverlappingPaths } from "./paths";
import { translate, type MessageKey } from "./i18n";
import type { Locale, Observation, PresetToggles, QuarantineEntry } from "./types";

export interface CheckedSummary {
  count: number;
  bytes: number;
  paths: string[];
}

export interface StagedQuarantineSummary {
  count: number;
  bytes: number;
}

export interface RowSubtextOptions {
  mode: "overview" | "dumps";
  minAgeDays: number;
  locale: Locale;
  nowMs?: number;
}

export function computeMaxAllocatedBytes(items: ReadonlyArray<Pick<Observation, "allocatedBytes">>): number {
  let max = 1;
  for (const item of items) {
    if (item.allocatedBytes != null && item.allocatedBytes > max) {
      max = item.allocatedBytes;
    }
  }
  return max;
}

export function computeBarWidth(
  obs: Pick<Observation, "allocatedBytes">,
  maxBytes: number
): number {
  if (obs.allocatedBytes == null || obs.allocatedBytes <= 0 || maxBytes <= 0) {
    return 0;
  }
  return Math.max(4, Math.min(100, Math.round((obs.allocatedBytes / maxBytes) * 100)));
}

export function summarizeCheckedObservations(
  measured: ReadonlyArray<Pick<Observation, "path" | "eligible" | "allocatedBytes">>,
  checkedPaths: ReadonlySet<string>
): CheckedSummary {
  const eligibleChecked = measured.filter((item) => item.eligible && checkedPaths.has(item.path));
  const paths = pruneOverlappingPaths(eligibleChecked.map((item) => item.path));
  const nonOverlapping = new Set(paths);
  let count = 0;
  let bytes = 0;
  for (const item of eligibleChecked) {
    if (nonOverlapping.has(item.path)) {
      count++;
      bytes += item.allocatedBytes ?? 0;
    }
  }
  return { count, bytes, paths };
}

export function formatRowSubtext(
  obs: Pick<Observation, "app" | "category" | "hint" | "hintKey" | "modTimeUnix" | "status">,
  opts: RowSubtextOptions
): string {
  const t = (key: MessageKey) => translate(opts.locale, key);
  const parts: string[] = [];
  if (obs.app && obs.app !== "—") {
    parts.push(obs.app);
  }
  if (
    opts.mode === "dumps" ||
    obs.category === "possible_dump" ||
    opts.minAgeDays > 0 ||
    obs.hintKey?.startsWith("hint.pkg_") ||
    obs.hintKey?.startsWith("hint.worktree_")
  ) {
    const age = formatAgeDays(obs.modTimeUnix, opts.nowMs ?? Date.now(), opts.locale);
    if (age) parts.push(age);
  }
  if (obs.status === "partial") {
    parts.push(t("list.subPartial"));
  } else if (obs.status === "duplicate_hardlink") {
    parts.push(t("list.subHardlink"));
  } else if (obs.status === "skipped_symlink") {
    parts.push(t("list.subSymlink"));
  } else if (obs.status === "skipped_mount") {
    parts.push(t("list.subMount"));
  }
  const localizedHint = formatObservationHint(obs, opts.locale);
  if (localizedHint) {
    parts.push(localizedHint);
  }
  return parts.join(" · ");
}

export function formatAttentionSubtext(
  obs: Pick<Observation, "status" | "detail" | "hint" | "hintKey">,
  locale: Locale
): string {
  const t = (key: MessageKey) => translate(locale, key);
  if (obs.status === "permission_denied") {
    return t("list.attentionPermission");
  }
  if (obs.status === "timeout") {
    return t("list.attentionTimeout");
  }
  return obs.detail || formatObservationHint(obs, locale) || t("list.attentionFallback");
}

export function countEnabledScanPresets(presets: PresetToggles): number {
  let count = 0;
  for (const [key, enabled] of Object.entries(presets)) {
    if (key !== "hprofDumps" && enabled) {
      count++;
    }
  }
  return count;
}

export function summarizeStagedQuarantine(
  entries: ReadonlyArray<Pick<QuarantineEntry, "status" | "allocatedBytes">>
): StagedQuarantineSummary {
  let count = 0;
  let bytes = 0;
  for (const entry of entries) {
    if (entry.status === "staged") {
      count++;
      bytes += entry.allocatedBytes || 0;
    }
  }
  return { count, bytes };
}
