import { formatBinaryBytes } from "./format";
import { translate } from "./i18n";
import type { DiffItem, DiffStatus, HistoryEntry, Locale } from "./types";

export type DiffFilter = "changed" | "shrank" | "grew" | "added_removed" | "all";

export interface ComparisonSelection {
  beforeId: string;
  afterId: string;
}

export function pickDefaultComparison(
  entries: HistoryEntry[],
  currentBefore: string,
  currentAfter: string,
  previousLatestId: string = ""
): ComparisonSelection {
  if (entries.length === 0) {
    return { beforeId: "", afterId: "" };
  }
  const ids = new Set(entries.map((entry) => entry.id));
  if (entries.length === 1) {
    return { beforeId: "", afterId: entries[0].id };
  }

  const latestChanged = Boolean(previousLatestId) && entries[0].id !== previousLatestId;
  const hasValidBefore = Boolean(currentBefore) && ids.has(currentBefore);
  const hasValidAfter = Boolean(currentAfter) && ids.has(currentAfter);
  if (!latestChanged && hasValidBefore && hasValidAfter) {
    return { beforeId: currentBefore, afterId: currentAfter };
  }

  // Entries arrive newest-first: compare previous scan (Before) vs latest scan (After).
  return {
    beforeId: entries[1].id,
    afterId: entries[0].id
  };
}

export function isChangedStatus(status: DiffStatus): boolean {
  return (
    status === "shrank" ||
    status === "removed" ||
    status === "grew" ||
    status === "added"
  );
}

export function filterDiffItems(items: DiffItem[], filter: DiffFilter): DiffItem[] {
  switch (filter) {
    case "changed":
      return items.filter((item) => isChangedStatus(item.status));
    case "shrank":
      return items.filter((item) => item.status === "shrank" || item.status === "removed");
    case "grew":
      return items.filter((item) => item.status === "grew" || item.status === "added");
    case "added_removed":
      return items.filter((item) => item.status === "added" || item.status === "removed");
    case "all":
      return items;
  }
}

export function formatSignedBytes(deltaBytes: number, locale: Locale = "pt-BR"): string {
  if (!Number.isFinite(deltaBytes) || deltaBytes === 0) {
    return "0 B";
  }
  const sign = deltaBytes > 0 ? "+" : "-";
  return `${sign}${formatBinaryBytes(Math.abs(deltaBytes), locale)}`;
}

export function formatHistoryTimestamp(isoString: string, locale: Locale = "pt-BR"): string {
  if (!isoString) return "—";
  const parsed = Date.parse(isoString);
  if (Number.isNaN(parsed)) return isoString;
  return new Intl.DateTimeFormat(locale, {
    day: "2-digit",
    month: "2-digit",
    hour: "2-digit",
    minute: "2-digit"
  }).format(new Date(parsed));
}

export function formatHistoryOptionLabel(
  entry: HistoryEntry,
  locale: Locale = "pt-BR"
): string {
  const when = formatHistoryTimestamp(entry.generatedAt, locale);
  const free = formatBinaryBytes(entry.volumeAvailableBytes, locale);
  const count = entry.overviewCount + entry.dumpsCount;
  return translate(locale, "history.optionLabel", { when, free, count });
}
