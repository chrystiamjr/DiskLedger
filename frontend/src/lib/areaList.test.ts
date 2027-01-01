import { describe, expect, it } from "vitest";
import {
  computeBarWidth,
  computeMaxAllocatedBytes,
  countEnabledScanPresets,
  formatAttentionSubtext,
  formatRowSubtext,
  summarizeCheckedObservations,
  summarizeStagedQuarantine
} from "./areaList";
import type { PresetToggles } from "./types";

describe("computeMaxAllocatedBytes & computeBarWidth", () => {
  it("computes positive bar percentages clamped between 4 and 100", () => {
    const max = computeMaxAllocatedBytes([
      { allocatedBytes: null },
      { allocatedBytes: 50 },
      { allocatedBytes: 1000 }
    ]);
    expect(max).toBe(1000);
    expect(computeMaxAllocatedBytes([])).toBe(1);

    expect(computeBarWidth({ allocatedBytes: null }, max)).toBe(0);
    expect(computeBarWidth({ allocatedBytes: 0 }, max)).toBe(0);
    expect(computeBarWidth({ allocatedBytes: 1 }, max)).toBe(4);
    expect(computeBarWidth({ allocatedBytes: 500 }, max)).toBe(50);
    expect(computeBarWidth({ allocatedBytes: 2000 }, max)).toBe(100);
  });
});

describe("summarizeCheckedObservations", () => {
  it("prunes overlapping checked paths and sums only eligible non-overlapping bytes", () => {
    const measured = [
      { path: "/Users/dev/.cache", eligible: true, allocatedBytes: 500 },
      { path: "/Users/dev/.cache/sub", eligible: true, allocatedBytes: 200 },
      { path: "/Users/dev/.npm", eligible: true, allocatedBytes: null },
      { path: "/Users/dev/.git", eligible: false, allocatedBytes: 999 }
    ];
    const checked = new Set([
      "/Users/dev/.cache",
      "/Users/dev/.cache/sub",
      "/Users/dev/.npm",
      "/Users/dev/.git"
    ]);
    expect(summarizeCheckedObservations(measured, checked)).toEqual({
      count: 2,
      bytes: 500,
      paths: ["/Users/dev/.npm", "/Users/dev/.cache"]
    });
  });
});

describe("formatRowSubtext & formatAttentionSubtext", () => {
  const nowMs = Date.UTC(2026, 11, 30, 12, 0, 0);
  const oldUnix = Math.floor((nowMs - 45 * 86400 * 1000) / 1000);

  it("combines app, age, status markers, and localized hints", () => {
    const dumpText = formatRowSubtext(
      {
        app: "IntelliJ IDEA",
        category: "possible_dump",
        hint: "fallback",
        hintKey: "hint.possible_dump",
        modTimeUnix: oldUnix,
        status: "duplicate_hardlink"
      },
      { mode: "dumps", minAgeDays: 0, locale: "en-US", nowMs }
    );
    expect(dumpText).toContain("IntelliJ IDEA");
    expect(dumpText).toContain("45 days ago");
    expect(dumpText).toContain("hard link");

    const pkgText = formatRowSubtext(
      {
        app: "—",
        category: "cache_location",
        hint: "",
        hintKey: "hint.pkg_bun",
        modTimeUnix: oldUnix,
        status: "partial"
      },
      { mode: "overview", minAgeDays: 0, locale: "pt-BR", nowMs }
    );
    expect(pkgText).toContain("45 dias");
    expect(pkgText).toContain("parcial");

    expect(
      formatRowSubtext(
        {
          app: "",
          category: "unknown",
          hint: "",
          modTimeUnix: 0,
          status: "skipped_symlink"
        },
        { mode: "overview", minAgeDays: 30, locale: "en-US", nowMs }
      )
    ).toContain("symlink");

    expect(
      formatRowSubtext(
        {
          app: "",
          category: "virtual_disk",
          hint: "",
          hintKey: "hint.orbstack_mount",
          modTimeUnix: 0,
          status: "skipped_mount"
        },
        { mode: "overview", minAgeDays: 0, locale: "en-US", nowMs }
      )
    ).toContain("mount");
  });

  it("formats attention subtext for permission, timeout, detail, and fallback", () => {
    expect(
      formatAttentionSubtext({ status: "permission_denied", detail: "", hint: "" }, "en-US")
    ).toContain("Full Disk Access");
    expect(
      formatAttentionSubtext({ status: "timeout", detail: "", hint: "" }, "en-US")
    ).toContain("Time limit");
    expect(
      formatAttentionSubtext({ status: "not_scanned", detail: "Budget exhausted", hint: "" }, "en-US")
    ).toBe("Budget exhausted");
    expect(
      formatAttentionSubtext({ status: "not_scanned", detail: "", hint: "" }, "en-US")
    ).toContain("incomplete");
  });
});

describe("countEnabledScanPresets & summarizeStagedQuarantine", () => {
  it("counts all enabled area presets excluding hprofDumps", () => {
    const presets: PresetToggles = {
      docker: true,
      simulators: true,
      aiModels: true,
      packageStores: true,
      agentWorktrees: false,
      applications: false,
      buildCaches: true,
      userCaches: false,
      personalFolders: false,
      hprofDumps: true
    };
    expect(countEnabledScanPresets(presets)).toBe(5);
  });

  it("sums only staged quarantine entries", () => {
    expect(
      summarizeStagedQuarantine([
        { status: "staged", allocatedBytes: 100 },
        { status: "restored", allocatedBytes: 500 },
        { status: "staged", allocatedBytes: 0 },
        { status: "staged", allocatedBytes: 250 }
      ])
    ).toEqual({ count: 3, bytes: 350 });
  });
});
