export function installWailsShim({ fixture, mode }) {
  const listeners = new Map();
  const copiedCommands = [];

  function emit(name, payload) {
    const fns = listeners.get(name) || [];
    for (const fn of fns) fn(payload);
  }

  window.runtime = {
    EventsOnMultiple(name, cb) {
      if (!listeners.has(name)) listeners.set(name, new Set());
      listeners.get(name).add(cb);
      return () => listeners.get(name)?.delete(cb);
    },
    EventsOn(name, cb) {
      return window.runtime.EventsOnMultiple(name, cb);
    },
    EventsOff(name) {
      listeners.delete(name);
    },
    ClipboardSetText: async (text) => {
      copiedCommands.push(String(text));
      return true;
    }
  };

  const ptModes = new Set([
    "ai-verify",
    "ai-hf",
    "ai-ollama",
    "runtime-verify",
    "pkg-verify",
    "history-verify"
  ]);

  const settings = {
    language: ptModes.has(mode) ? "pt-BR" : "auto",
    presets: {
      docker: true,
      simulators: true,
      aiModels: true,
      packageStores: true,
      agentWorktrees: true,
      applications: true,
      buildCaches: true,
      userCaches: true,
      personalFolders: true,
      hprofDumps: true
    },
    customRoots: [],
    dumpScanFolders: [fixture.homeDir || "/Users/test"],
    excludedPatterns: ["node_modules", ".git"],
    budgetSeconds: 30,
    areaTimeoutSeconds: 15,
    overviewDepth: 0,
    maxChildren: 200,
    minDisplayMiB: 0,
    largeFileMiB: 100,
    includeLargeFilesByDefault: false,
    dumpMinSizeMB: 0,
    dumpMinAgeDays: 0,
    appDetection: true
  };

  const scanObservations =
    mode === "ai-verify" || mode === "ai-hf" || mode === "ai-ollama"
      ? fixture.aiObservations || []
      : mode === "runtime-verify"
        ? fixture.runtimeObservations || []
        : mode === "pkg-verify"
          ? fixture.pkgObservations || []
          : fixture.observations || [];

  const GiB = 1024 ** 3;
  let historyScanSeq = 0;
  let historyEntries = Array.isArray(fixture.history) ? [...fixture.history] : [];
  const compareCalls = [];

  const historyEntry1 = {
    id: "scan-1",
    generatedAt: "2026-12-30T14:10:00Z",
    volumePath: "~",
    volumeTotalBytes: 500 * GiB,
    volumeUsedBytes: 420 * GiB,
    volumeAvailableBytes: 80 * GiB,
    overviewCount: 3,
    dumpsCount: 1,
    totalMeasuredBytes: 52 * GiB,
    quarantineCount: 0,
    quarantineBytes: 0
  };
  const historyEntry2 = {
    id: "scan-2",
    generatedAt: "2026-12-30T14:42:00Z",
    volumePath: "~",
    volumeTotalBytes: 500 * GiB,
    volumeUsedBytes: 406 * GiB,
    volumeAvailableBytes: 94 * GiB,
    overviewCount: 3,
    dumpsCount: 0,
    totalMeasuredBytes: 39 * GiB,
    quarantineCount: 1,
    quarantineBytes: 2 * GiB
  };
  const historyDiff = {
    before: historyEntry1,
    after: historyEntry2,
    volumeAvailableDelta: 14 * GiB,
    volumeUsedDelta: -14 * GiB,
    measuredDelta: -13 * GiB,
    quarantineBytesDelta: 2 * GiB,
    quarantineCountDelta: 1,
    grewCount: 1,
    shrankCount: 1,
    addedCount: 0,
    removedCount: 1,
    unchangedCount: 1,
    unmeasuredCount: 0,
    items: [
      {
        path: "~/Library/Developer/CoreSimulator",
        kind: "directory",
        category: "simulators",
        source: "overview",
        status: "shrank",
        beforeBytes: 28 * GiB,
        afterBytes: 16 * GiB,
        deltaBytes: -12 * GiB
      },
      {
        path: "~/Desktop/heap.hprof",
        kind: "file",
        category: "possible_dump",
        source: "dumps",
        status: "removed",
        beforeBytes: 2 * GiB,
        afterBytes: null,
        deltaBytes: -2 * GiB
      },
      {
        path: "~/.cache/huggingface",
        kind: "directory",
        category: "ai_models",
        source: "overview",
        status: "grew",
        beforeBytes: 18 * GiB,
        afterBytes: 19 * GiB,
        deltaBytes: 1 * GiB
      },
      {
        path: "~/Library/Caches/pnpm",
        kind: "directory",
        category: "cache_location",
        source: "overview",
        status: "unchanged",
        beforeBytes: 4 * GiB,
        afterBytes: 4 * GiB,
        deltaBytes: 0
      }
    ]
  };

  window.go = {
    bridge: {
      App: {
        GetVolumeInfo: async () => ({
          path: fixture.homeDir || "/Users/test",
          totalBytes: 500 * GiB,
          usedBytes: 420 * GiB,
          availableBytes: 80 * GiB
        }),
        GetSettings: async () => settings,
        SaveSettings: async (s) => s,
        ResetSettings: async () => settings,
        ListQuarantine: async () => fixture.quarantine || [],
        ListScanHistory: async () => historyEntries,
        CompareScans: async (beforeId, afterId) => {
          compareCalls.push({ beforeId, afterId });
          return historyDiff;
        },
        ListLocalSnapshots: async () =>
          fixture.snapshots || {
            available: true,
            snapshots: [],
            guidedThinCommand: "tmutil thinlocalsnapshots / 10000000000 1",
            checkedAtUnix: Math.floor(Date.now() / 1000)
          },
        StartFullScan: async () => {
          setTimeout(() => {
            for (const obs of scanObservations) emit("scan:observation", obs);
            emit("scan:progress", {
              completed: 1,
              total: 1,
              currentPath: "",
              elapsedMs: 120,
              phase: "done",
              percent: 100
            });
            if (mode === "history-verify") {
              historyScanSeq += 1;
              historyEntries =
                historyScanSeq === 1 ? [historyEntry1] : [historyEntry2, historyEntry1];
              emit("history:updated", historyEntries);
            }
            emit("scan:done", {
              scanId: "e2e-" + (historyScanSeq || 1),
              mode: "full",
              count: scanObservations.length,
              cancelled: false,
              elapsedMs: 120
            });
          }, 30);
        },
        InspectRoot: async (root) => {
          const drillObs = root === fixture.hfDrillPath ? fixture.hfDrillObservations || [] : [];
          setTimeout(() => {
            for (const obs of drillObs) emit("scan:observation", obs);
            emit("scan:done", {
              scanId: "e2e-drill",
              mode: "inspect",
              root,
              count: drillObs.length,
              cancelled: false,
              elapsedMs: 25
            });
          }, 25);
        },
        RetryArea: async () => {},
        ScanDumps: async () => {},
        CancelScan: async () => {},
        SelectDirectory: async () => "",
        StageToQuarantine: async () => [],
        RestoreFromQuarantine: async () => ({}),
        PurgeQuarantine: async () => [],
        RevealInFinder: async () => {},
        ExportDiagnosticReport: async (req) => ({
          saved: true,
          cancelled: false,
          path: "/Users/test/Desktop/diskledger-report.md",
          displayPath: "~/Desktop/diskledger-report.md",
          format: req?.format || "markdown",
          bytesWritten: 512
        })
      }
    }
  };

  return { copiedCommands, compareCalls };
}
