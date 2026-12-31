import { describe, expect, it } from "vitest";
import {
  applyObservationEvent,
  applyScanDoneEvent,
  applyStagedRemoval,
  beginScanTransition,
  createInitialScanState,
  createRetryOrigin,
  getVisibleObservations,
  resolveRetryObservationTarget,
  rollbackScanTransition,
  shouldCancelOnNavigateOverview
} from "./scanState";
import type { Observation } from "./types";

function makeObs(path: string, overrides: Partial<Observation> = {}): Observation {
  return {
    id: `directory:${path}`,
    path,
    displayPath: path,
    kind: "directory",
    status: "complete",
    category: "cache_location",
    risk: "low",
    reviewPriority: 0,
    actionMode: "quarantine",
    eligible: true,
    hint: "",
    guidedCommand: "",
    detail: "",
    allocatedBytes: 4096,
    logicalBytes: 4096,
    hardLinks: 0,
    app: "",
    modTimeUnix: 0,
    canDrill: true,
    ...overrides
  };
}

describe("scan coordinator transitions and rollback", () => {
  it("handles full scan start, observation routing, completion, and staged removal", () => {
    const initial = createInitialScanState();
    const { next: started } = beginScanTransition(initial, { mode: "full", includeDumps: true });
    expect(started.isScanning).toBe(true);
    expect(started.inFlightScans).toBe(1);
    expect(started.activeScanMode).toBe("full");
    expect(started.dumpsScannedOnce).toBe(true);

    let s = applyObservationEvent(started, makeObs("/Users/a/.cache", { source: "overview" }), "overview");
    s = applyObservationEvent(
      s,
      makeObs("/Users/a/heap.hprof", { source: "dumps", category: "possible_dump", kind: "file" }),
      "overview"
    );
    expect(s.overviewObservations).toHaveLength(1);
    expect(s.dumpsObservations).toHaveLength(1);

    const done = applyScanDoneEvent(
      s,
      { scanId: "s1", mode: "full", count: 2, cancelled: false, elapsedMs: 50 },
      "overview"
    );
    expect(done.ignored).toBe(false);
    expect(done.next.hasScanned).toBe(true);
    expect(done.next.isScanning).toBe(false);
    expect(done.next.selectedPath).toBe("/Users/a/.cache");

    const afterStage = applyStagedRemoval(
      { ...done.next, checkedPaths: new Set(["/Users/a/.cache"]) },
      ["/Users/a/.cache"],
      "overview"
    );
    expect(afterStage.overviewObservations).toHaveLength(0);
    expect(afterStage.checkedPaths.size).toBe(0);
    expect(afterStage.selectedPath).toBeNull();
    expect(applyStagedRemoval(afterStage, [], "overview")).toBe(afterStage);
  });

  it("rolls back dumps scan completely on RPC failure (including previous dumps list)", () => {
    const priorDump = makeObs("/Users/a/old.hprof", { category: "possible_dump", kind: "file" });
    const before = {
      ...createInitialScanState(),
      dumpsObservations: [priorDump],
      selectedPath: priorDump.path,
      checkedPaths: new Set([priorDump.path])
    };
    const { next, rollback } = beginScanTransition(before, { mode: "dumps" });
    expect(next.dumpsObservations).toHaveLength(0);
    expect(next.selectedPath).toBeNull();

    const restored = rollbackScanTransition(next, rollback);
    expect(restored.isScanning).toBe(false);
    expect(restored.dumpsObservations).toEqual([priorDump]);
    expect(restored.selectedPath).toBe(priorDump.path);
    expect(restored.checkedPaths.has(priorDump.path)).toBe(true);
  });

  it("preserves prior scanning state when a superseding scan fails to start", () => {
    const first = beginScanTransition(createInitialScanState(), {
      mode: "full",
      includeDumps: false
    }).next;
    const { next: second, rollback } = beginScanTransition(first, {
      mode: "inspect",
      rootPath: "/Users/a/.cache",
      nextDrillStack: ["/Users/a/.cache"]
    });
    expect(second.inFlightScans).toBe(2);

    const rolled = rollbackScanTransition(second, rollback);
    expect(rolled.inFlightScans).toBe(1);
    expect(rolled.isScanning).toBe(true);
    expect(rolled.activeScanMode).toBe("full");
    expect(rolled.drillStack).toEqual([]);
  });

  it("routes inspect, dumps, and retry observations and ignores stale scan:done events", () => {
    // Inspect scan filters out observations outside root.
    let s = beginScanTransition(createInitialScanState(), {
      mode: "inspect",
      rootPath: "/Users/a/.cache",
      nextDrillStack: ["/Users/a/.cache"]
    }).next;
    s = applyObservationEvent(s, makeObs("/Users/a/other"), "overview");
    expect(s.inspectObservations).toHaveLength(0);
    s = applyObservationEvent(s, makeObs("/Users/a/.cache/sub"), "overview");
    expect(s.inspectObservations).toHaveLength(1);
    expect(s.selectedPath).toBe("/Users/a/.cache/sub");
    expect(getVisibleObservations(s, "overview")).toHaveLength(1);

    // Mismatched root on scan:done is ignored.
    const wrongRoot = applyScanDoneEvent(
      s,
      { scanId: "i1", mode: "inspect", root: "/Users/a/other", count: 0, cancelled: false, elapsedMs: 10 },
      "overview"
    );
    expect(wrongRoot.ignored).toBe(true);

    // Mismatched mode on scan:done is ignored.
    const wrongMode = applyScanDoneEvent(
      s,
      { scanId: "i2", mode: "full", count: 0, cancelled: false, elapsedMs: 10 },
      "overview"
    );
    expect(wrongMode.ignored).toBe(true);

    // Superseded scan:done decrements inFlightScans and is ignored.
    const nested = beginScanTransition(s, { mode: "retry", path: "/Users/a/.cache/sub" }).next;
    const supersededDone = applyScanDoneEvent(
      nested,
      { scanId: "old", mode: "inspect", root: "/Users/a/.cache", count: 1, cancelled: true, elapsedMs: 10 },
      "overview"
    );
    expect(supersededDone.ignored).toBe(true);
    expect(supersededDone.next.inFlightScans).toBe(1);

    // Retry observation updates inspect list when originating from inspect view.
    const retried = applyObservationEvent(
      supersededDone.next,
      makeObs("/Users/a/.cache/sub", { allocatedBytes: 8192 }),
      "overview"
    );
    expect(retried.inspectObservations[0]?.allocatedBytes).toBe(8192);

    // Dumps scan ignores non-dump observations.
    let d = beginScanTransition(createInitialScanState(), { mode: "dumps" }).next;
    d = applyObservationEvent(d, makeObs("/Users/a/random.txt", { category: "personal_files" }), "dumps");
    expect(d.dumpsObservations).toHaveLength(0);
    d = applyObservationEvent(
      d,
      makeObs("/Users/a/app.hprof", { category: "possible_dump", kind: "file" }),
      "dumps"
    );
    expect(d.dumpsObservations).toHaveLength(1);
    expect(d.selectedPath).toBe("/Users/a/app.hprof");
    expect(getVisibleObservations(d, "dumps")).toHaveLength(1);

    // Completing direct dumps scan keeps dumpsScannedOnce true even when hasScanned is false.
    const dumpsDone = applyScanDoneEvent(
      { ...d, selectedPath: null },
      { scanId: "d1", mode: "dumps", count: 1, cancelled: false, elapsedMs: 12 },
      "dumps"
    );
    expect(dumpsDone.next.dumpsScannedOnce).toBe(true);
    expect(dumpsDone.next.hasScanned).toBe(false);
    expect(dumpsDone.next.selectedPath).toBe("/Users/a/app.hprof");

    // Cancelling direct dumps scan with 0 items resets dumpsScannedOnce to false.
    const dumpsEmptyCancel = applyScanDoneEvent(
      beginScanTransition(createInitialScanState(), { mode: "dumps" }).next,
      { scanId: "d2", mode: "dumps", count: 0, cancelled: true, elapsedMs: 5 },
      "dumps"
    );
    expect(dumpsEmptyCancel.next.dumpsScannedOnce).toBe(false);

    // Overview retry routes to overview list.
    const ovRetry = beginScanTransition(createInitialScanState(), {
      mode: "retry",
      path: "/Users/a/Downloads"
    }).next;
    const ovUpdated = applyObservationEvent(ovRetry, makeObs("/Users/a/Downloads"), "overview");
    expect(ovUpdated.overviewObservations).toHaveLength(1);

    // Full scan completing while on dumps tab selects first dump.
    const fullOnDumps = beginScanTransition(createInitialScanState(), {
      mode: "full",
      includeDumps: true
    }).next;
    const withDump = applyObservationEvent(
      fullOnDumps,
      makeObs("/Users/a/x.hprof", { source: "dumps", category: "possible_dump" }),
      "dumps"
    );
    const doneOnDumps = applyScanDoneEvent(
      withDump,
      { scanId: "f2", mode: "full", count: 1, cancelled: false, elapsedMs: 10 },
      "dumps"
    );
    expect(doneOnDumps.next.selectedPath).toBe("/Users/a/x.hprof");
  });
});

describe("shouldCancelOnNavigateOverview", () => {
  it("cancels both inspect and retry scans when navigating back to overview", () => {
    expect(shouldCancelOnNavigateOverview(true, "inspect")).toBe(true);
    expect(shouldCancelOnNavigateOverview(true, "retry")).toBe(true);
    expect(shouldCancelOnNavigateOverview(true, "overview")).toBe(false);
    expect(shouldCancelOnNavigateOverview(true, "dumps")).toBe(false);
    expect(shouldCancelOnNavigateOverview(false, "inspect")).toBe(false);
    expect(shouldCancelOnNavigateOverview(false, "retry")).toBe(false);
    expect(shouldCancelOnNavigateOverview(true, null)).toBe(false);
  });
});

describe("resolveRetryObservationTarget", () => {
  it("routes overview retries to overview even if drillStack changes", () => {
    const origin = createRetryOrigin([]);
    expect(origin).toEqual({ view: "overview" });
    expect(resolveRetryObservationTarget(origin, "/Users/a/.cache", "/Users/a/.cache", [])).toBe(
      "overview"
    );
  });

  it("routes inspect retries to inspect only while viewing the originating root", () => {
    const origin = createRetryOrigin(["/Users/a/Workspace", "/Users/a/Workspace/app"]);
    expect(origin).toEqual({ view: "inspect", root: "/Users/a/Workspace/app" });
    expect(
      resolveRetryObservationTarget(
        origin,
        "/Users/a/Workspace/app/node_modules",
        "/Users/a/Workspace/app/node_modules",
        ["/Users/a/Workspace", "/Users/a/Workspace/app"]
      )
    ).toBe("inspect");
    expect(
      resolveRetryObservationTarget(
        origin,
        "/Users/a/Workspace/app/node_modules",
        "/Users/a/Workspace/app/node_modules",
        []
      )
    ).toBe("ignore");
  });

  it("ignores mismatched paths or missing retry state", () => {
    const origin = createRetryOrigin([]);
    expect(resolveRetryObservationTarget(origin, "/Users/a/.cache", "/Users/a/.yarn", [])).toBe(
      "ignore"
    );
    expect(resolveRetryObservationTarget(null, "/Users/a/.cache", "/Users/a/.cache", [])).toBe(
      "ignore"
    );
  });
});
