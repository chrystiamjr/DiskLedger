import {
  CompareScans,
  ExportDiagnosticReport,
  GetSettings,
  ListLocalSnapshots,
  ListScanHistory,
  ResetSettings,
  SaveSettings
} from "../../wailsjs/go/bridge/App";
import { config as wailsConfig, report as wailsReport } from "../../wailsjs/go/models";
import { ClipboardSetText, EventsOn } from "../../wailsjs/runtime/runtime";
import { summarizeStagedQuarantine } from "./areaList";
import type {
  ExportReportResult,
  HistoryEntry,
  Locale,
  Observation,
  ProgressEvent,
  QuarantineEntry,
  ReportFormat,
  ScanDiff,
  ScanDoneEvent,
  Settings,
  SnapshotReport,
  VolumeInfo
} from "./types";

export interface ExportReportInput {
  format: ReportFormat;
  locale: Locale;
  volume: VolumeInfo | null;
  homeDir: string;
  overview: Observation[];
  dumps: Observation[];
  drillStack: string[];
  inspectObservations: Observation[];
  snapshots: SnapshotReport | null;
  quarantineEntries: QuarantineEntry[];
}

export interface BackendEventHandlers {
  onProgress: (ev: ProgressEvent) => void;
  onObservation: (obs: Observation) => void;
  onScanDone: (ev: ScanDoneEvent) => void;
  onQuarantineUpdated: (entries: QuarantineEntry[]) => void;
  onHistoryUpdated: (entries: HistoryEntry[]) => void;
}

export function normalizeSnapshotReport(raw: Partial<SnapshotReport> | null | undefined): SnapshotReport {
  return {
    available: Boolean(raw?.available),
    unavailableReason: raw?.unavailableReason,
    detail: raw?.detail,
    snapshots: Array.isArray(raw?.snapshots) ? (raw.snapshots as SnapshotReport["snapshots"]) : [],
    guidedThinCommand: raw?.guidedThinCommand ?? "",
    checkedAtUnix: raw?.checkedAtUnix ?? 0
  };
}

export function buildExportRequestPayload(input: ExportReportInput) {
  const staged = summarizeStagedQuarantine(input.quarantineEntries);
  return {
    format: input.format,
    locale: input.locale,
    volume: input.volume ?? {
      path: input.homeDir || "/",
      totalBytes: 0,
      usedBytes: 0,
      availableBytes: 0
    },
    overview: input.overview,
    dumps: input.dumps,
    drillPath:
      input.drillStack.length > 0 ? input.drillStack[input.drillStack.length - 1] : "",
    drillItems: input.drillStack.length > 0 ? input.inspectObservations : [],
    snapshots: input.snapshots ?? {
      available: false,
      unavailableReason: "",
      snapshots: [],
      guidedThinCommand: "",
      checkedAtUnix: 0
    },
    quarantineCount: staged.count,
    quarantineBytes: staged.bytes
  };
}

export async function fetchSettings(): Promise<Settings | null> {
  const loaded = await GetSettings();
  return loaded ? (loaded as unknown as Settings) : null;
}

export async function persistSettings(next: Settings): Promise<Settings> {
  const saved = await SaveSettings(wailsConfig.Settings.createFrom(next));
  return saved as unknown as Settings;
}

export async function restoreDefaultSettings(): Promise<Settings> {
  const reset = await ResetSettings();
  return reset as unknown as Settings;
}

export async function fetchScanHistory(): Promise<HistoryEntry[]> {
  const list = await ListScanHistory();
  return Array.isArray(list) ? (list as unknown as HistoryEntry[]) : [];
}

export async function fetchScanDiff(beforeId: string, afterId: string): Promise<ScanDiff | null> {
  const result = await CompareScans(beforeId, afterId);
  return (result as unknown as ScanDiff) ?? null;
}

export async function fetchLocalSnapshots(): Promise<SnapshotReport> {
  const raw = await ListLocalSnapshots();
  return normalizeSnapshotReport(raw as unknown as Partial<SnapshotReport>);
}

export async function exportReport(input: ExportReportInput): Promise<ExportReportResult> {
  const payload = buildExportRequestPayload(input);
  const result = await ExportDiagnosticReport(wailsReport.ExportRequest.createFrom(payload));
  return result as unknown as ExportReportResult;
}

export async function copyTextToClipboard(
  text: string,
  wailsCopy: (value: string) => Promise<boolean> = ClipboardSetText,
  browserCopy?: (value: string) => Promise<void>
): Promise<boolean> {
  if (!text) return false;
  try {
    if (await wailsCopy(text)) {
      return true;
    }
  } catch {
    // Fall back to browser clipboard API when Wails runtime clipboard is unavailable.
  }
  try {
    const write =
      browserCopy ??
      ((value: string) => {
        if (typeof navigator === "undefined" || !navigator.clipboard?.writeText) {
          return Promise.reject(new Error("clipboard unavailable"));
        }
        return navigator.clipboard.writeText(value);
      });
    await write(text);
    return true;
  } catch {
    return false;
  }
}

export function subscribeBackendEvents(
  handlers: BackendEventHandlers,
  register: (eventName: string, cb: (...data: unknown[]) => void) => () => void = EventsOn,
  hasRuntime: boolean = typeof window !== "undefined" &&
    Boolean((window as unknown as { runtime?: unknown }).runtime)
): () => void {
  if (!hasRuntime) {
    return () => {};
  }
  const unsubscribers = [
    register("scan:progress", (ev) => handlers.onProgress(ev as ProgressEvent)),
    register("scan:observation", (obs) => handlers.onObservation(obs as Observation)),
    register("scan:done", (ev) => handlers.onScanDone(ev as ScanDoneEvent)),
    register("quarantine:updated", (entries) =>
      handlers.onQuarantineUpdated(Array.isArray(entries) ? (entries as QuarantineEntry[]) : [])
    ),
    register("history:updated", (entries) =>
      handlers.onHistoryUpdated(Array.isArray(entries) ? (entries as HistoryEntry[]) : [])
    )
  ];

  return () => {
    for (const unsub of unsubscribers) {
      try {
        unsub();
      } catch {
        // Ignore runtime teardown errors.
      }
    }
  };
}
