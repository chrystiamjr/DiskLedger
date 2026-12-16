import type { ScanMode } from "./types";

export type RetryOrigin =
  | { view: "overview" }
  | { view: "inspect"; root: string };

export function shouldCancelOnNavigateOverview(
  isScanning: boolean,
  activeScanMode: ScanMode | null
): boolean {
  return isScanning && (activeScanMode === "inspect" || activeScanMode === "retry");
}

export function createRetryOrigin(drillStack: string[]): RetryOrigin {
  if (drillStack.length > 0) {
    return { view: "inspect", root: drillStack[drillStack.length - 1] };
  }
  return { view: "overview" };
}

export function resolveRetryObservationTarget(
  origin: RetryOrigin | null,
  retryingPath: string | null,
  obsPath: string,
  drillStack: string[]
): "overview" | "inspect" | "ignore" {
  if (!origin || !retryingPath || obsPath !== retryingPath) {
    return "ignore";
  }
  if (origin.view === "overview") {
    return "overview";
  }
  const currentInspectRoot = drillStack[drillStack.length - 1];
  if (currentInspectRoot === origin.root) {
    return "inspect";
  }
  return "ignore";
}
