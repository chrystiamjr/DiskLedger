import { describe, expect, it } from "vitest";
import {
  filterDiffItems,
  formatHistoryOptionLabel,
  formatHistoryTimestamp,
  formatSignedBytes,
  isChangedStatus,
  pickDefaultComparison
} from "./historyDiff";
import type { DiffItem, HistoryEntry } from "./types";

function makeEntry(id: string, generatedAt: string, freeBytes: number): HistoryEntry {
  return {
    id,
    generatedAt,
    volumePath: "~",
    volumeTotalBytes: 500 * 1024 ** 3,
    volumeUsedBytes: 500 * 1024 ** 3 - freeBytes,
    volumeAvailableBytes: freeBytes,
    overviewCount: 10,
    dumpsCount: 2,
    totalMeasuredBytes: 40 * 1024 ** 3,
    quarantineCount: 0,
    quarantineBytes: 0
  };
}

describe("pickDefaultComparison", () => {
  it("returns empty selection for no entries", () => {
    expect(pickDefaultComparison([], "a", "b")).toEqual({ beforeId: "", afterId: "" });
  });

  it("selects only afterId when a single scan exists", () => {
    const entries = [makeEntry("scan-1", "2026-12-29T14:00:00Z", 80 * 1024 ** 3)];
    expect(pickDefaultComparison(entries, "", "")).toEqual({ beforeId: "", afterId: "scan-1" });
  });

  it("defaults to previous vs latest when 2+ scans exist", () => {
    const entries = [
      makeEntry("scan-3", "2026-12-29T15:00:00Z", 95 * 1024 ** 3),
      makeEntry("scan-2", "2026-12-29T14:30:00Z", 85 * 1024 ** 3),
      makeEntry("scan-1", "2026-12-29T14:00:00Z", 80 * 1024 ** 3)
    ];
    expect(pickDefaultComparison(entries, "", "")).toEqual({
      beforeId: "scan-2",
      afterId: "scan-3"
    });
  });

  it("preserves user selection when both IDs remain present", () => {
    const entries = [
      makeEntry("scan-3", "2026-12-29T15:00:00Z", 95 * 1024 ** 3),
      makeEntry("scan-2", "2026-12-29T14:30:00Z", 85 * 1024 ** 3),
      makeEntry("scan-1", "2026-12-29T14:00:00Z", 80 * 1024 ** 3)
    ];
    expect(pickDefaultComparison(entries, "scan-1", "scan-3")).toEqual({
      beforeId: "scan-1",
      afterId: "scan-3"
    });
  });

  it("advances to previous vs latest when a new scan arrives", () => {
    const entries = [
      makeEntry("scan-4", "2026-12-29T15:30:00Z", 110 * 1024 ** 3),
      makeEntry("scan-3", "2026-12-29T15:00:00Z", 95 * 1024 ** 3),
      makeEntry("scan-2", "2026-12-29T14:30:00Z", 85 * 1024 ** 3)
    ];
    expect(pickDefaultComparison(entries, "scan-2", "scan-3", "scan-3")).toEqual({
      beforeId: "scan-3",
      afterId: "scan-4"
    });
  });

  it("falls back to default if a previously selected ID was pruned", () => {
    const entries = [
      makeEntry("scan-3", "2026-12-29T15:00:00Z", 95 * 1024 ** 3),
      makeEntry("scan-2", "2026-12-29T14:30:00Z", 85 * 1024 ** 3)
    ];
    expect(pickDefaultComparison(entries, "scan-0-pruned", "scan-3")).toEqual({
      beforeId: "scan-2",
      afterId: "scan-3"
    });
  });
});

describe("filterDiffItems & isChangedStatus", () => {
  const items: DiffItem[] = [
    {
      path: "~/shrank",
      kind: "dir",
      category: "simulators",
      source: "overview",
      status: "shrank",
      beforeBytes: 2048,
      afterBytes: 1024,
      deltaBytes: -1024
    },
    {
      path: "~/removed.hprof",
      kind: "file",
      category: "possible_dump",
      source: "dumps",
      status: "removed",
      beforeBytes: 4096,
      afterBytes: null,
      deltaBytes: -4096
    },
    {
      path: "~/grew",
      kind: "dir",
      category: "ai_models",
      source: "overview",
      status: "grew",
      beforeBytes: 1024,
      afterBytes: 3072,
      deltaBytes: 2048
    },
    {
      path: "~/added",
      kind: "dir",
      category: "cache_location",
      source: "overview",
      status: "added",
      beforeBytes: null,
      afterBytes: 512,
      deltaBytes: 512
    },
    {
      path: "~/same",
      kind: "dir",
      category: "cache_location",
      source: "overview",
      status: "unchanged",
      beforeBytes: 1024,
      afterBytes: 1024,
      deltaBytes: 0
    },
    {
      path: "~/denied",
      kind: "dir",
      category: "personal_files",
      source: "overview",
      status: "unmeasured",
      beforeBytes: 1024,
      afterBytes: null,
      deltaBytes: 0
    }
  ];

  it("identifies changed statuses accurately", () => {
    expect(isChangedStatus("shrank")).toBe(true);
    expect(isChangedStatus("removed")).toBe(true);
    expect(isChangedStatus("grew")).toBe(true);
    expect(isChangedStatus("added")).toBe(true);
    expect(isChangedStatus("unchanged")).toBe(false);
    expect(isChangedStatus("unmeasured")).toBe(false);
  });

  it("filters by every DiffFilter mode", () => {
    expect(filterDiffItems(items, "changed").map((i) => i.path)).toEqual([
      "~/shrank",
      "~/removed.hprof",
      "~/grew",
      "~/added"
    ]);
    expect(filterDiffItems(items, "shrank").map((i) => i.path)).toEqual([
      "~/shrank",
      "~/removed.hprof"
    ]);
    expect(filterDiffItems(items, "grew").map((i) => i.path)).toEqual(["~/grew", "~/added"]);
    expect(filterDiffItems(items, "added_removed").map((i) => i.path)).toEqual([
      "~/removed.hprof",
      "~/added"
    ]);
    expect(filterDiffItems(items, "all")).toHaveLength(6);
  });
});

describe("formatting helpers", () => {
  it("formats signed binary bytes for pt-BR and en-US", () => {
    expect(formatSignedBytes(0, "pt-BR")).toBe("0 B");
    expect(formatSignedBytes(Number.NaN, "en-US")).toBe("0 B");
    expect(formatSignedBytes(2 * 1024 ** 3, "pt-BR")).toBe("+2,0 GiB");
    expect(formatSignedBytes(-1536 * 1024, "en-US")).toBe("-1.5 MiB");
  });

  it("formats timestamps safely with fallbacks", () => {
    expect(formatHistoryTimestamp("", "pt-BR")).toBe("—");
    expect(formatHistoryTimestamp("not-a-date", "en-US")).toBe("not-a-date");
    const formatted = formatHistoryTimestamp("2026-12-29T14:30:00Z", "en-US");
    expect(formatted.length).toBeGreaterThan(4);
  });

  it("builds localized history option labels", () => {
    const entry = makeEntry("scan-1", "2026-12-29T14:30:00Z", 80 * 1024 ** 3);
    const pt = formatHistoryOptionLabel(entry, "pt-BR");
    const en = formatHistoryOptionLabel(entry, "en-US");
    expect(pt).toContain("80,0 GiB livres");
    expect(pt).toContain("12 itens");
    expect(en).toContain("80.0 GiB free");
    expect(en).toContain("12 items");
  });
});
