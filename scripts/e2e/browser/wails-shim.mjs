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
  const fixtureHistory = Array.isArray(fixture.history) ? fixture.history : [];
  const fixtureHistoryDiff = fixture.historyDiff || null;
  let historyScanSeq = 0;
  // In history-verify mode we start empty and progressively reveal the real Go-generated
  // before/after snapshots across the two user-triggered scans.
  let historyEntries = mode === "history-verify" ? [] : [...fixtureHistory];
  const compareCalls = [];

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
          return fixtureHistoryDiff;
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
            if (mode === "history-verify" && fixtureHistory.length >= 2) {
              historyScanSeq += 1;
              const beforeEntry = fixtureHistory[1];
              const afterEntry = fixtureHistory[0];
              historyEntries = historyScanSeq === 1 ? [beforeEntry] : [afterEntry, beforeEntry];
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

  return { fixture, copiedCommands, compareCalls };
}
