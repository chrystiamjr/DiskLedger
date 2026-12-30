import { describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
  CompareScans: vi.fn(),
  ExportDiagnosticReport: vi.fn(),
  GetSettings: vi.fn(),
  ListLocalSnapshots: vi.fn(),
  ListScanHistory: vi.fn(),
  ResetSettings: vi.fn(),
  SaveSettings: vi.fn(),
  settingsCreateFrom: vi.fn((x: unknown) => x),
  exportCreateFrom: vi.fn((x: unknown) => x)
}));

vi.mock("../../wailsjs/go/bridge/App", () => ({
  CompareScans: mocks.CompareScans,
  ExportDiagnosticReport: mocks.ExportDiagnosticReport,
  GetSettings: mocks.GetSettings,
  ListLocalSnapshots: mocks.ListLocalSnapshots,
  ListScanHistory: mocks.ListScanHistory,
  ResetSettings: mocks.ResetSettings,
  SaveSettings: mocks.SaveSettings
}));

vi.mock("../../wailsjs/go/models", () => ({
  config: { Settings: { createFrom: mocks.settingsCreateFrom } },
  report: { ExportRequest: { createFrom: mocks.exportCreateFrom } }
}));

vi.mock("../../wailsjs/runtime/runtime", () => ({
  ClipboardSetText: vi.fn(async () => false),
  EventsOn: vi.fn(() => () => {})
}));

import {
  buildExportRequestPayload,
  copyTextToClipboard,
  exportReport,
  fetchLocalSnapshots,
  fetchScanDiff,
  fetchScanHistory,
  fetchSettings,
  normalizeSnapshotReport,
  persistSettings,
  restoreDefaultSettings,
  subscribeBackendEvents
} from "./bridge";
import type { Settings } from "./types";

describe("bridge DTO normalization & RPC adapters", () => {
  it("normalizes SnapshotReport payloads safely", () => {
    expect(normalizeSnapshotReport(null)).toEqual({
      available: false,
      unavailableReason: undefined,
      detail: undefined,
      snapshots: [],
      guidedThinCommand: "",
      checkedAtUnix: 0
    });
    expect(
      normalizeSnapshotReport({
        available: true,
        snapshots: [{ name: "snap-1", volume: "/", kind: "timemachine" }],
        guidedThinCommand: "tmutil thin",
        checkedAtUnix: 123
      })
    ).toEqual({
      available: true,
      unavailableReason: undefined,
      detail: undefined,
      snapshots: [{ name: "snap-1", volume: "/", kind: "timemachine" }],
      guidedThinCommand: "tmutil thin",
      checkedAtUnix: 123
    });
  });

  it("builds ExportRequest payload with fallbacks and staged quarantine totals", () => {
    const emptyPayload = buildExportRequestPayload({
      format: "json",
      locale: "en-US",
      volume: null,
      homeDir: "",
      overview: [],
      dumps: [],
      drillStack: [],
      inspectObservations: [],
      snapshots: null,
      quarantineEntries: [
        {
          id: "1",
          batchId: "b1",
          originalPath: "/a",
          quarantinedPath: "/q/a",
          kind: "file",
          category: "cache_location",
          allocatedBytes: 400,
          stagedAt: "2026-12-30T00:00:00Z",
          status: "staged"
        }
      ]
    });
    expect(emptyPayload.volume.path).toBe("/");
    expect(emptyPayload.drillPath).toBe("");
    expect(emptyPayload.quarantineCount).toBe(1);
    expect(emptyPayload.quarantineBytes).toBe(400);

    const drilledPayload = buildExportRequestPayload({
      format: "markdown",
      locale: "pt-BR",
      volume: { path: "/Users/dev", totalBytes: 100, usedBytes: 60, availableBytes: 40 },
      homeDir: "/Users/dev",
      overview: [],
      dumps: [],
      drillStack: ["/Users/dev/.cache"],
      inspectObservations: [],
      snapshots: {
        available: true,
        snapshots: [],
        guidedThinCommand: "tmutil",
        checkedAtUnix: 42
      },
      quarantineEntries: []
    });
    expect(drilledPayload.drillPath).toBe("/Users/dev/.cache");
    expect(drilledPayload.snapshots.checkedAtUnix).toBe(42);
  });

  it("bridges settings, history, diff, snapshots, and report export", async () => {
    const sampleSettings = { language: "pt-BR" } as Settings;
    mocks.GetSettings.mockResolvedValueOnce(sampleSettings).mockResolvedValueOnce(null);
    mocks.SaveSettings.mockResolvedValueOnce(sampleSettings);
    mocks.ResetSettings.mockResolvedValueOnce(sampleSettings);
    mocks.ListScanHistory.mockResolvedValueOnce([{ id: "s1" }]).mockResolvedValueOnce(null);
    mocks.CompareScans.mockResolvedValueOnce({ measuredDelta: -10 }).mockResolvedValueOnce(null);
    mocks.ListLocalSnapshots.mockResolvedValueOnce({ available: true, snapshots: [] });
    mocks.ExportDiagnosticReport.mockResolvedValueOnce({
      saved: true,
      cancelled: false,
      format: "json",
      bytesWritten: 10
    });

    expect(await fetchSettings()).toEqual(sampleSettings);
    expect(await fetchSettings()).toBeNull();
    expect(await persistSettings(sampleSettings)).toEqual(sampleSettings);
    expect(await restoreDefaultSettings()).toEqual(sampleSettings);
    expect(await fetchScanHistory()).toEqual([{ id: "s1" }]);
    expect(await fetchScanHistory()).toEqual([]);
    expect(await fetchScanDiff("a", "b")).toEqual({ measuredDelta: -10 });
    expect(await fetchScanDiff("a", "b")).toBeNull();
    expect((await fetchLocalSnapshots()).available).toBe(true);
    expect(
      (
        await exportReport({
          format: "json",
          locale: "en-US",
          volume: null,
          homeDir: "/Users/dev",
          overview: [],
          dumps: [],
          drillStack: [],
          inspectObservations: [],
          snapshots: null,
          quarantineEntries: []
        })
      ).saved
    ).toBe(true);
  });
});

describe("copyTextToClipboard", () => {
  it("uses Wails clipboard first, then falls back to browser clipboard", async () => {
    expect(await copyTextToClipboard("")).toBe(false);
    expect(await copyTextToClipboard("cmd", async () => true)).toBe(true);

    const browserCopy = vi.fn(async () => {});
    expect(
      await copyTextToClipboard(
        "cmd",
        async () => {
          throw new Error("no wails");
        },
        browserCopy
      )
    ).toBe(true);
    expect(browserCopy).toHaveBeenCalledWith("cmd");

    expect(
      await copyTextToClipboard(
        "cmd",
        async () => false,
        async () => {
          throw new Error("denied");
        }
      )
    ).toBe(false);
    expect(await copyTextToClipboard("cmd", async () => false)).toBe(false);
  });
});

describe("subscribeBackendEvents", () => {
  it("returns no-op when runtime is absent and forwards + unsubscribes all 5 events when present", () => {
    const noop = subscribeBackendEvents(
      {
        onProgress: vi.fn(),
        onObservation: vi.fn(),
        onScanDone: vi.fn(),
        onQuarantineUpdated: vi.fn(),
        onHistoryUpdated: vi.fn()
      },
      vi.fn(),
      false
    );
    expect(() => noop()).not.toThrow();

    const listeners = new Map<string, (...args: unknown[]) => void>();
    const unsubCalls: string[] = [];
    const register = (name: string, cb: (...args: unknown[]) => void) => {
      listeners.set(name, cb);
      return () => {
        unsubCalls.push(name);
        if (name === "history:updated") throw new Error("ignore teardown");
      };
    };

    const handlers = {
      onProgress: vi.fn(),
      onObservation: vi.fn(),
      onScanDone: vi.fn(),
      onQuarantineUpdated: vi.fn(),
      onHistoryUpdated: vi.fn()
    };

    const unsub = subscribeBackendEvents(handlers, register, true);
    listeners.get("scan:progress")?.({ completed: 1, total: 2, currentPath: "/a", elapsedMs: 5 });
    listeners.get("scan:observation")?.({ path: "/a" });
    listeners.get("scan:done")?.({ scanId: "1", mode: "full", count: 1, cancelled: false, elapsedMs: 10 });
    listeners.get("quarantine:updated")?.([{ id: "q1" }]);
    listeners.get("quarantine:updated")?.(null);
    listeners.get("history:updated")?.([{ id: "h1" }]);
    listeners.get("history:updated")?.(null);

    expect(handlers.onProgress).toHaveBeenCalledTimes(1);
    expect(handlers.onObservation).toHaveBeenCalledTimes(1);
    expect(handlers.onScanDone).toHaveBeenCalledTimes(1);
    expect(handlers.onQuarantineUpdated).toHaveBeenNthCalledWith(1, [{ id: "q1" }]);
    expect(handlers.onQuarantineUpdated).toHaveBeenNthCalledWith(2, []);
    expect(handlers.onHistoryUpdated).toHaveBeenNthCalledWith(1, [{ id: "h1" }]);
    expect(handlers.onHistoryUpdated).toHaveBeenNthCalledWith(2, []);

    expect(() => unsub()).not.toThrow();
    expect(unsubCalls).toHaveLength(5);
  });
});
