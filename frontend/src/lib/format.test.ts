import { describe, it, expect } from "vitest";
import {
  formatBinaryBytes,
  hasSharedApfsBlocks,
  sharedApfsBytes,
  upsertAndSortObservations,
  splitObservations,
  formatQuarantineError,
  formatVolumeUsedPercent,
  formatAgeDays,
  formatElapsed,
  filterByMinAgeDays,
  filterByMinDisplayMiB,
  formatCategoryLabel,
  formatRiskLabel,
  formatActionModeLabel,
  formatStatusShort,
  formatStagedAt,
  formatSnapshotDate,
  formatObservationHint,
  isMeaningfullySparse,
  parseInlineCode
} from "./format";
import type { Observation } from "./types";

function makeObs(overrides: Partial<Observation> & { path: string }): Observation {
  const { path, ...rest } = overrides;
  return {
    id: `directory:${path}`,
    path,
    displayPath: path,
    kind: "directory",
    status: "complete",
    category: "cache_location",
    risk: "medium",
    reviewPriority: 0,
    actionMode: "quarantine",
    eligible: true,
    hint: "Inspect cached packages",
    guidedCommand: "",
    detail: "",
    allocatedBytes: 1024 * 1024,
    logicalBytes: null,
    hardLinks: 0,
    app: "",
    modTimeUnix: 0,
    canDrill: true,
    ...rest
  };
}

describe("formatBinaryBytes", () => {
  it("formats null, negative, bytes, KiB, MiB, and GiB", () => {
    expect(formatBinaryBytes(null)).toBe("—");
    expect(formatBinaryBytes(-1)).toBe("—");
    expect(formatBinaryBytes(512)).toBe("512 B");
    expect(formatBinaryBytes(1536)).toBe("1,5 KiB");
    expect(formatBinaryBytes(1024 * 1024 * 2)).toBe("2,0 MiB");
    expect(formatBinaryBytes(1024 * 1024 * 1024, "en-US")).toBe("1.0 GiB");
  });
});

describe("upsertAndSortObservations", () => {
  it("sorts by reviewPriority asc, then allocatedBytes desc, then path asc", () => {
    let list: Observation[] = [];
    list = upsertAndSortObservations(
      list,
      makeObs({ path: "/Users/alice/Downloads", reviewPriority: 1, allocatedBytes: 5000 })
    );
    list = upsertAndSortObservations(
      list,
      makeObs({ path: "/Users/alice/.npm/_cacache", reviewPriority: 0, allocatedBytes: 1000 })
    );
    list = upsertAndSortObservations(
      list,
      makeObs({ path: "/Users/alice/.gradle/caches", reviewPriority: 0, allocatedBytes: 4000 })
    );
    list = upsertAndSortObservations(
      list,
      makeObs({ path: "/Users/alice/Workspace", reviewPriority: 2, allocatedBytes: 9000 })
    );

    expect(list.map((o) => o.path)).toEqual([
      "/Users/alice/.gradle/caches",
      "/Users/alice/.npm/_cacache",
      "/Users/alice/Downloads",
      "/Users/alice/Workspace"
    ]);
  });

  it("deduplicates by path when retrying an incomplete area", () => {
    const initial = [
      makeObs({
        path: "/Users/alice/Workspace",
        status: "timeout",
        allocatedBytes: null,
        reviewPriority: 2
      }),
      makeObs({
        path: "/Users/alice/.gradle/caches",
        status: "complete",
        allocatedBytes: 2048,
        reviewPriority: 0
      })
    ];

    const updated = upsertAndSortObservations(
      initial,
      makeObs({
        path: "/Users/alice/Workspace",
        status: "complete",
        allocatedBytes: 8192,
        reviewPriority: 2
      })
    );

    expect(updated).toHaveLength(2);
    const ws = updated.find((o) => o.path === "/Users/alice/Workspace");
    expect(ws?.status).toBe("complete");
    expect(ws?.allocatedBytes).toBe(8192);
  });
});

describe("splitObservations", () => {
  it("separates measured observations from timeout and permission_denied items", () => {
    const items = [
      makeObs({ path: "/a", status: "complete", allocatedBytes: 500 }),
      makeObs({ path: "/b", status: "timeout", allocatedBytes: null }),
      makeObs({ path: "/c", status: "permission_denied", allocatedBytes: null }),
      makeObs({ path: "/d", status: "partial", allocatedBytes: 300 }),
      makeObs({ path: "/e", status: "not_scanned", allocatedBytes: null }),
      makeObs({ path: "/f", status: "cancelled", allocatedBytes: null })
    ];

    const { measured, attention } = splitObservations(items);
    expect(measured.map((o) => o.path)).toEqual(["/a", "/d"]);
    expect(attention.map((o) => o.path)).toEqual(["/b", "/c", "/e", "/f"]);
  });
});

describe("formatQuarantineError", () => {
  it("translates backend quarantine errors cleanly", () => {
    expect(formatQuarantineError(new Error("restore destination already exists: /a"))).toContain("já existe");
    expect(formatQuarantineError("cross-device move is not supported")).toContain("mesmo volume");
    expect(formatQuarantineError("path is not eligible for quarantine")).toContain("elegível");
    expect(formatQuarantineError("quarantine entry not found")).toContain("não encontrado");
    expect(formatQuarantineError("outside quarantine root")).toContain("quarentena");
    expect(formatQuarantineError("")).toContain("quarentena");
  });
});

describe("formatVolumeUsedPercent, formatAgeDays, formatElapsed", () => {
  it("computes clamped percentages and durations", () => {
    expect(formatVolumeUsedPercent(0, 0)).toBe(0);
    expect(formatVolumeUsedPercent(80, 100)).toBe(80);
    expect(formatVolumeUsedPercent(120, 100)).toBe(100);

    const now = Date.UTC(2026, 11, 14, 12, 0, 0);
    expect(formatAgeDays(0, now)).toBe("");
    expect(formatAgeDays(Math.floor(now / 1000) - 3600, now)).toBe("hoje");
    expect(formatAgeDays(Math.floor(now / 1000) - 86400, now)).toBe("há 1 dia");
    expect(formatAgeDays(Math.floor(now / 1000) - 86400 * 19, now)).toBe("há 19 dias");
    expect(formatElapsed(-1)).toBe("0 ms");
    expect(formatElapsed(450)).toBe("450 ms");
    expect(formatElapsed(2350)).toBe("2,4 s");
    expect(formatElapsed(2350, "en-US")).toBe("2.4 s");
  });
});

describe("filters and sparse helpers", () => {
  it("filters by minDisplayMiB and minAgeDays", () => {
    const small = makeObs({ path: "/a", allocatedBytes: 5 * 1024 * 1024 });
    const big = makeObs({ path: "/b", allocatedBytes: 200 * 1024 * 1024 });
    const res = filterByMinDisplayMiB([small, big], 50);
    expect(res.visible.map((x) => x.path)).toEqual(["/b"]);
    expect(res.hiddenCount).toBe(1);
    expect(filterByMinDisplayMiB([small, big], 0).hiddenCount).toBe(0);

    const nowMs = Date.UTC(2026, 11, 29, 12, 0, 0);
    const daySec = 24 * 60 * 60;
    const nowSec = Math.floor(nowMs / 1000);
    const recent = makeObs({ path: "/recent", modTimeUnix: nowSec - 2 * daySec });
    const old35d = makeObs({ path: "/old35", modTimeUnix: nowSec - 35 * daySec });
    const unknownAge = makeObs({ path: "/unknown", modTimeUnix: 0 });
    expect(filterByMinAgeDays([recent, old35d, unknownAge], 0, nowMs).hiddenCount).toBe(0);
    const aged = filterByMinAgeDays([recent, old35d, unknownAge], 30, nowMs);
    expect(aged.visible.map((i) => i.path)).toEqual(["/old35"]);
    expect(aged.hiddenCount).toBe(2);
  });

  it("evaluates APFS shared blocks and sparse logical vs allocated differences", () => {
    expect(hasSharedApfsBlocks({ allocatedBytes: 1024, privateBytes: 512 })).toBe(true);
    expect(hasSharedApfsBlocks({ allocatedBytes: 1024, privateBytes: 1024 })).toBe(false);
    expect(sharedApfsBytes({ allocatedBytes: 1024, privateBytes: 256 })).toBe(768);
    expect(sharedApfsBytes({ allocatedBytes: 1024, privateBytes: null })).toBe(0);

    expect(
      isMeaningfullySparse({ allocatedBytes: 6.5 * 1024 * 1024, logicalBytes: 8 * 1024 ** 4 }, "pt-BR")
    ).toBe(true);
    expect(isMeaningfullySparse({ allocatedBytes: null, logicalBytes: 1024 }, "en-US")).toBe(false);
    expect(isMeaningfullySparse({ allocatedBytes: 2048, logicalBytes: 1024 }, "en-US")).toBe(false);
  });
});

describe("label and timestamp formatters", () => {
  it("formats category, risk, action mode, status, hints, and dates", () => {
    expect(formatCategoryLabel("virtual_disk")).toBe("Disco virtual");
    expect(formatCategoryLabel("simulators")).toBe("Simuladores Xcode");
    expect(formatCategoryLabel("ai_models")).toBe("Modelos de IA / LLM");
    expect(formatCategoryLabel("unknown")).toBe("Área de armazenamento");
    expect(formatRiskLabel("high")).toBe("Alto");
    expect(formatRiskLabel("")).toBe("—");
    expect(formatActionModeLabel("guided")).toBe("Guiado");
    expect(formatActionModeLabel("")).toBe("—");
    expect(formatStatusShort("permission_denied", "en-US")).toBe("no access");

    expect(
      formatObservationHint({ hint: "Fallback", hintKey: "hint.gradle_caches" }, "en-US")
    ).toBe("Inspect build and dependency caches");
    expect(formatObservationHint({ hint: "Custom hint" }, "en-US")).toBe("Custom hint");

    const now = Date.UTC(2026, 11, 16, 15, 0, 0);
    expect(formatStagedAt("", now)).toBe("—");
    expect(formatStagedAt("not-a-date", now)).toBe("not-a-date");
    expect(formatStagedAt(new Date(now - 20_000).toISOString(), now)).toBe("agora");
    expect(formatStagedAt("2026-12-15T12:30:00Z", now)).toMatch(/\d{2}\/\d{2}/);

    expect(formatSnapshotDate(0, "en-US")).toBe("");
    const unix = Math.floor(Date.UTC(2026, 11, 18, 15, 30, 0) / 1000);
    expect(formatSnapshotDate(unix, "en-US")).toContain("2026");
  });
});

describe("parseInlineCode", () => {
  it("splits backtick spans safely into plain and code segments", () => {
    expect(parseInlineCode("")).toEqual([]);
    expect(parseInlineCode("Plain text only")).toEqual([{ text: "Plain text only", code: false }]);
    expect(parseInlineCode("Run `docker system df` now")).toEqual([
      { text: "Run ", code: false },
      { text: "docker system df", code: true },
      { text: " now", code: false }
    ]);
    expect(parseInlineCode("`a` and `b`")).toEqual([
      { text: "a", code: true },
      { text: " and ", code: false },
      { text: "b", code: true }
    ]);
    expect(parseInlineCode("Unmatched `backtick stays plain")).toEqual([
      { text: "Unmatched `backtick stays plain", code: false }
    ]);
  });
});
