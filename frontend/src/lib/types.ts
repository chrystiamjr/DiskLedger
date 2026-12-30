export type ObservationStatus =
  | "complete"
  | "partial"
  | "timeout"
  | "permission_denied"
  | "cancelled"
  | "skipped_symlink"
  | "skipped_mount"
  | "duplicate_hardlink"
  | "not_scanned";

export type Category =
  | "virtual_disk"
  | "simulators"
  | "ai_models"
  | "developer_tools"
  | "cache_location"
  | "development_artifacts"
  | "possible_dump"
  | "applications"
  | "personal_files"
  | "backups"
  | "repository_metadata"
  | "system"
  | "unknown";

export type Risk = "high" | "medium" | "low";

export type ActionMode = "quarantine" | "guided" | "readonly";

export interface Observation {
  id: string;
  path: string;
  displayPath: string;
  kind: string;
  status: ObservationStatus;
  category: Category;
  risk: Risk;
  reviewPriority: number;
  actionMode: ActionMode;
  eligible: boolean;
  criticalProtected?: boolean;
  isVirtualDisk?: boolean;
  noticeKey?: string;
  noticeSeverity?: "info" | "warn" | "danger";
  hint: string;
  hintKey?: string;
  guidedCommand: string;
  guidedCommands?: string[];
  detail: string;
  allocatedBytes: number | null;
  logicalBytes: number | null;
  privateBytes?: number | null;
  hardLinks: number;
  app: string;
  modTimeUnix: number;
  canDrill: boolean;
  source?: string;
}

export interface ProgressEvent {
  completed: number;
  total: number;
  currentPath: string;
  elapsedMs: number;
  phase?: string;
  percent?: number;
}

export interface ScanDoneEvent {
  scanId: string;
  mode: string;
  root?: string;
  count: number;
  cancelled: boolean;
  error?: string;
  elapsedMs: number;
}

export interface VolumeInfo {
  path: string;
  totalBytes: number;
  usedBytes: number;
  availableBytes: number;
}

export interface QuarantineEntry {
  id: string;
  batchId: string;
  originalPath: string;
  quarantinedPath: string;
  kind: string;
  category: string;
  allocatedBytes: number;
  stagedAt: string;
  status: string;
}

export interface PresetToggles {
  docker: boolean;
  simulators: boolean;
  aiModels: boolean;
  packageStores: boolean;
  agentWorktrees: boolean;
  applications: boolean;
  buildCaches: boolean;
  userCaches: boolean;
  personalFolders: boolean;
  hprofDumps: boolean;
}

export type LanguagePreference = "auto" | "en-US" | "pt-BR";

export type Locale = "en-US" | "pt-BR";

export interface Settings {
  language: LanguagePreference;
  presets: PresetToggles;
  customRoots: string[];
  dumpScanFolders: string[];
  excludedPatterns: string[];
  budgetSeconds: number;
  areaTimeoutSeconds: number;
  overviewDepth: number;
  maxChildren: number;
  minDisplayMiB: number;
  largeFileMiB: number;
  includeLargeFilesByDefault: boolean;
  dumpMinSizeMB: number;
  dumpMinAgeDays: number;
  appDetection: boolean;
}

export type ActiveTab = "overview" | "dumps" | "quarantine" | "history" | "settings";

export type ScanMode = "full" | "overview" | "inspect" | "retry" | "dumps";

export type ThemeMode = "light" | "dark";

export type SnapshotKind = "timemachine" | "system";

export interface LocalSnapshot {
  name: string;
  volume: string;
  dateToken?: string;
  createdAtUnix?: number;
  kind: SnapshotKind;
  guidedDeleteCommand?: string;
}

export interface SnapshotReport {
  available: boolean;
  unavailableReason?: string;
  detail?: string;
  snapshots: LocalSnapshot[];
  guidedThinCommand: string;
  checkedAtUnix: number;
}

export type ReportFormat = "json" | "markdown";

export interface ExportReportResult {
  saved: boolean;
  cancelled: boolean;
  path?: string;
  displayPath?: string;
  format: ReportFormat;
  bytesWritten: number;
}

export interface HistoryEntry {
  id: string;
  generatedAt: string;
  volumePath: string;
  volumeTotalBytes: number;
  volumeUsedBytes: number;
  volumeAvailableBytes: number;
  overviewCount: number;
  dumpsCount: number;
  totalMeasuredBytes: number;
  quarantineCount: number;
  quarantineBytes: number;
}

export type DiffStatus =
  | "grew"
  | "shrank"
  | "added"
  | "removed"
  | "unchanged"
  | "unmeasured";

export interface DiffItem {
  path: string;
  kind: string;
  category: string;
  source: string;
  status: DiffStatus;
  beforeBytes: number | null;
  afterBytes: number | null;
  deltaBytes: number;
  beforeStatus?: string;
  afterStatus?: string;
}

export interface ScanDiff {
  before: HistoryEntry;
  after: HistoryEntry;
  volumeAvailableDelta: number;
  volumeUsedDelta: number;
  measuredDelta: number;
  quarantineBytesDelta: number;
  quarantineCountDelta: number;
  grewCount: number;
  shrankCount: number;
  addedCount: number;
  removedCount: number;
  unchangedCount: number;
  unmeasuredCount: number;
  items: DiffItem[];
}
