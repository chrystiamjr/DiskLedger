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
  hint: string;
  guidedCommand: string;
  detail: string;
  allocatedBytes: number | null;
  logicalBytes: number | null;
  hardLinks: number;
  app: string;
  modTimeUnix: number;
  canDrill: boolean;
}

export interface ProgressEvent {
  completed: number;
  total: number;
  currentPath: string;
  elapsedMs: number;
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

export type ActiveTab = "overview" | "dumps" | "quarantine";

export type ScanMode = "overview" | "inspect" | "retry" | "dumps";

export type ThemeMode = "light" | "dark";
