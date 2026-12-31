import { upsertAndSortObservations } from "./format";
import type { ActiveTab, Observation, ProgressEvent, ScanDoneEvent, ScanMode } from "./types";

export type RetryOrigin =
  | { view: "overview" }
  | { view: "inspect"; root: string };

export interface ScanCoordinatorState {
  hasScanned: boolean;
  overviewObservations: Observation[];
  inspectObservations: Observation[];
  dumpsObservations: Observation[];
  dumpsScannedOnce: boolean;
  drillStack: string[];
  selectedPath: string | null;
  checkedPaths: Set<string>;
  activeScanMode: ScanMode | null;
  activeScanRoot: string;
  isScanning: boolean;
  inFlightScans: number;
  userCancelled: boolean;
  progress: ProgressEvent | null;
  retryingPath: string | null;
  retryOrigin: RetryOrigin | null;
}

export type ScanStartRequest =
  | { mode: "full"; includeDumps: boolean }
  | { mode: "inspect"; rootPath: string; nextDrillStack?: string[] }
  | { mode: "dumps" }
  | { mode: "retry"; path: string };

export interface ScanRollbackSnapshot {
  previous: ScanCoordinatorState;
}

export function createInitialScanState(): ScanCoordinatorState {
  return {
    hasScanned: false,
    overviewObservations: [],
    inspectObservations: [],
    dumpsObservations: [],
    dumpsScannedOnce: false,
    drillStack: [],
    selectedPath: null,
    checkedPaths: new Set(),
    activeScanMode: null,
    activeScanRoot: "",
    isScanning: false,
    inFlightScans: 0,
    userCancelled: false,
    progress: null,
    retryingPath: null,
    retryOrigin: null
  };
}

export function getVisibleObservations(
  state: ScanCoordinatorState,
  activeTab: ActiveTab
): Observation[] {
  if (activeTab === "dumps") return state.dumpsObservations;
  if (state.drillStack.length > 0) return state.inspectObservations;
  return state.overviewObservations;
}

export function beginScanTransition(
  state: ScanCoordinatorState,
  req: ScanStartRequest
): { next: ScanCoordinatorState; rollback: ScanRollbackSnapshot } {
  const rollback: ScanRollbackSnapshot = { previous: state };
  const base: ScanCoordinatorState = {
    ...state,
    userCancelled: false,
    inFlightScans: state.inFlightScans + 1,
    isScanning: true
  };

  switch (req.mode) {
    case "full":
      return {
        rollback,
        next: {
          ...base,
          drillStack: [],
          checkedPaths: new Set(),
          selectedPath: null,
          overviewObservations: [],
          dumpsObservations: [],
          dumpsScannedOnce: req.includeDumps,
          progress: {
            completed: 0,
            total: 0,
            currentPath: "",
            elapsedMs: 0,
            phase: "overview",
            percent: 2
          },
          retryingPath: null,
          retryOrigin: null,
          activeScanMode: "full",
          activeScanRoot: ""
        }
      };

    case "inspect":
      return {
        rollback,
        next: {
          ...base,
          drillStack: req.nextDrillStack ?? state.drillStack,
          checkedPaths: new Set(),
          selectedPath: null,
          inspectObservations: [],
          progress: null,
          retryingPath: null,
          retryOrigin: null,
          activeScanMode: "inspect",
          activeScanRoot: req.rootPath
        }
      };

    case "dumps":
      return {
        rollback,
        next: {
          ...base,
          checkedPaths: new Set(),
          selectedPath: null,
          dumpsObservations: [],
          dumpsScannedOnce: true,
          progress: null,
          retryingPath: null,
          retryOrigin: null,
          activeScanMode: "dumps",
          activeScanRoot: ""
        }
      };

    case "retry":
      return {
        rollback,
        next: {
          ...base,
          retryingPath: req.path,
          retryOrigin: createRetryOrigin(state.drillStack),
          progress: null,
          activeScanMode: "retry",
          activeScanRoot: req.path
        }
      };
  }
}

export function rollbackScanTransition(
  current: ScanCoordinatorState,
  rollback: ScanRollbackSnapshot
): ScanCoordinatorState {
  const prev = rollback.previous;
  const remainingInFlight = Math.max(0, current.inFlightScans - 1);
  if (remainingInFlight === 0) {
    return {
      ...prev,
      inFlightScans: 0,
      isScanning: false,
      activeScanMode: null,
      activeScanRoot: "",
      retryingPath: null,
      retryOrigin: null
    };
  }
  return {
    ...prev,
    inFlightScans: remainingInFlight,
    isScanning: true
  };
}

export function applyObservationEvent(
  state: ScanCoordinatorState,
  obs: Observation,
  activeTab: ActiveTab
): ScanCoordinatorState {
  if (!obs || !obs.path) return state;

  if (state.activeScanMode === "full") {
    if (obs.source === "dumps") {
      return {
        ...state,
        dumpsObservations: upsertAndSortObservations(state.dumpsObservations, obs)
      };
    }
    return {
      ...state,
      overviewObservations: upsertAndSortObservations(state.overviewObservations, obs)
    };
  }

  if (state.activeScanMode === "dumps") {
    if (obs.category !== "possible_dump" && !obs.path.toLowerCase().endsWith(".hprof")) {
      return state;
    }
    const nextDumps = upsertAndSortObservations(state.dumpsObservations, obs);
    return {
      ...state,
      dumpsObservations: nextDumps,
      selectedPath: !state.selectedPath && activeTab === "dumps"
        ? (nextDumps[0]?.path ?? null)
        : state.selectedPath
    };
  }

  if (state.activeScanMode === "inspect") {
    const currentRoot = state.activeScanRoot || state.drillStack[state.drillStack.length - 1];
    if (
      currentRoot &&
      obs.path !== currentRoot &&
      !obs.path.startsWith(currentRoot === "/" ? "/" : `${currentRoot}/`)
    ) {
      return state;
    }
    const nextInspect = upsertAndSortObservations(state.inspectObservations, obs);
    return {
      ...state,
      inspectObservations: nextInspect,
      selectedPath:
        !state.selectedPath && activeTab === "overview" && state.drillStack.length > 0
          ? (nextInspect[0]?.path ?? null)
          : state.selectedPath
    };
  }

  if (state.activeScanMode === "retry") {
    const target = resolveRetryObservationTarget(
      state.retryOrigin,
      state.retryingPath,
      obs.path,
      state.drillStack
    );
    if (target === "inspect") {
      return {
        ...state,
        inspectObservations: upsertAndSortObservations(state.inspectObservations, obs)
      };
    }
    if (target === "overview") {
      return {
        ...state,
        overviewObservations: upsertAndSortObservations(state.overviewObservations, obs)
      };
    }
  }

  return state;
}

export function applyScanDoneEvent(
  state: ScanCoordinatorState,
  ev: ScanDoneEvent,
  activeTab: ActiveTab
): {
  next: ScanCoordinatorState;
  ignored: boolean;
  finishedMode: string | null;
  wasUserCancelled: boolean;
} {
  const nextInFlight = Math.max(0, state.inFlightScans - 1);
  if (nextInFlight > 0) {
    return {
      next: { ...state, inFlightScans: nextInFlight },
      ignored: true,
      finishedMode: null,
      wasUserCancelled: false
    };
  }

  if (ev?.mode && state.activeScanMode && ev.mode !== state.activeScanMode) {
    return {
      next: { ...state, inFlightScans: 0 },
      ignored: true,
      finishedMode: null,
      wasUserCancelled: false
    };
  }

  const evRoot = ev?.root ?? "";
  if (
    (state.activeScanMode === "inspect" || state.activeScanMode === "retry") &&
    state.activeScanRoot &&
    evRoot !== state.activeScanRoot
  ) {
    return {
      next: { ...state, inFlightScans: 0 },
      ignored: true,
      finishedMode: null,
      wasUserCancelled: false
    };
  }

  const finishedMode = state.activeScanMode || ev?.mode || null;
  const wasUserCancelled = state.userCancelled;
  let hasScanned = state.hasScanned;
  let dumpsScannedOnce = state.dumpsScannedOnce;
  let selectedPath = state.selectedPath;

  if (finishedMode === "full") {
    if (
      state.overviewObservations.length > 0 ||
      state.dumpsObservations.length > 0 ||
      !ev?.cancelled
    ) {
      hasScanned = true;
      if (activeTab === "overview" && state.drillStack.length === 0) {
        selectedPath = state.overviewObservations[0]?.path ?? null;
      } else if (activeTab === "dumps") {
        selectedPath = state.dumpsObservations[0]?.path ?? null;
      }
    }
  } else if (finishedMode === "dumps") {
    if (state.dumpsObservations.length === 0 && ev?.cancelled) {
      dumpsScannedOnce = false;
    } else {
      dumpsScannedOnce = true;
      if (activeTab === "dumps" && !selectedPath) {
        selectedPath = state.dumpsObservations[0]?.path ?? null;
      }
    }
  }

  return {
    ignored: false,
    finishedMode,
    wasUserCancelled,
    next: {
      ...state,
      hasScanned,
      dumpsScannedOnce,
      selectedPath,
      inFlightScans: 0,
      userCancelled: false,
      isScanning: false,
      retryingPath: null,
      retryOrigin: null,
      activeScanMode: null,
      activeScanRoot: ""
    }
  };
}

export function applyStagedRemoval(
  state: ScanCoordinatorState,
  stagedPaths: Iterable<string>,
  activeTab: ActiveTab
): ScanCoordinatorState {
  const stagedSet = new Set(stagedPaths);
  if (stagedSet.size === 0) return state;

  const nextState: ScanCoordinatorState = {
    ...state,
    overviewObservations: state.overviewObservations.filter((obs) => !stagedSet.has(obs.path)),
    inspectObservations: state.inspectObservations.filter((obs) => !stagedSet.has(obs.path)),
    dumpsObservations: state.dumpsObservations.filter((obs) => !stagedSet.has(obs.path)),
    checkedPaths: new Set([...state.checkedPaths].filter((p) => !stagedSet.has(p)))
  };

  if (nextState.selectedPath && stagedSet.has(nextState.selectedPath)) {
    const visible = getVisibleObservations(nextState, activeTab);
    nextState.selectedPath = visible[0]?.path ?? null;
  }
  return nextState;
}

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
  if (!origin) return "ignore";
  if (retryingPath && obsPath !== retryingPath) {
    return "ignore";
  }
  if (origin.view === "inspect") {
    const activeRoot = drillStack[drillStack.length - 1];
    if (drillStack.length === 0 || activeRoot !== origin.root) {
      return "ignore";
    }
    return "inspect";
  }
  return "overview";
}
