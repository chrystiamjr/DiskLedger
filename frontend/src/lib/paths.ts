import type { Observation } from "./types";

function normalizePath(path: string): string {
  if (!path) return "";
  if (path === "/") return "/";
  return path.replace(/\/+$/, "");
}

export function shortenHomePath(path: string, homeDir?: string): string {
  if (!path || !homeDir) {
    return path;
  }
  const cleanHome = homeDir.length > 1 ? homeDir.replace(/\/+$/, "") : homeDir;
  if (!cleanHome || cleanHome === "/") {
    return path;
  }
  if (path === cleanHome) {
    return "~";
  }
  if (path.startsWith(`${cleanHome}/`)) {
    return `~${path.slice(cleanHome.length)}`;
  }
  return path;
}

export function inferHomeDirFromObservation(obs: Observation): string {
  if (!obs.path || !obs.displayPath) {
    return "";
  }
  if (obs.displayPath === "~") {
    return obs.path;
  }
  if (obs.displayPath.startsWith("~/")) {
    const suffix = obs.displayPath.slice(1);
    if (obs.path.endsWith(suffix)) {
      return obs.path.slice(0, obs.path.length - suffix.length);
    }
  }
  return "";
}

export function pathsOverlap(a: string, b: string): boolean {
  const cleanA = normalizePath(a);
  const cleanB = normalizePath(b);
  if (!cleanA || !cleanB) return false;
  if (cleanA === cleanB) return true;
  if (cleanA === "/") return cleanB.startsWith("/");
  if (cleanB === "/") return cleanA.startsWith("/");
  return cleanA.startsWith(`${cleanB}/`) || cleanB.startsWith(`${cleanA}/`);
}

export function hasOverlappingPaths(paths: Iterable<string>): boolean {
  const list = Array.from(paths);
  for (let i = 0; i < list.length; i++) {
    for (let j = i + 1; j < list.length; j++) {
      if (pathsOverlap(list[i], list[j])) {
        return true;
      }
    }
  }
  return false;
}

export function toggleNonOverlappingPath(
  current: ReadonlySet<string>,
  path: string,
  checked: boolean
): { next: Set<string>; deselected: string[] } {
  const next = new Set(current);
  if (!checked) {
    next.delete(path);
    return { next, deselected: [] };
  }

  const deselected: string[] = [];
  for (const existing of current) {
    if (existing !== path && pathsOverlap(existing, path)) {
      next.delete(existing);
      deselected.push(existing);
    }
  }
  next.add(path);
  return { next, deselected };
}

export function pruneOverlappingPaths(paths: Iterable<string>): string[] {
  const unique = Array.from(new Set(paths));
  unique.sort((a, b) => {
    const lenDiff = normalizePath(a).length - normalizePath(b).length;
    return lenDiff !== 0 ? lenDiff : a.localeCompare(b);
  });

  const kept: string[] = [];
  for (const candidate of unique) {
    if (!kept.some((existing) => pathsOverlap(existing, candidate))) {
      kept.push(candidate);
    }
  }
  return kept;
}

export function breadcrumbLabel(path: string, homeDir: string): string {
  const clean = normalizePath(path);
  if (!clean || clean === "/") return "/";
  const cleanHome = normalizePath(homeDir);
  if (cleanHome && clean === cleanHome) return "~";
  const idx = clean.lastIndexOf("/");
  return idx >= 0 && idx < clean.length - 1 ? clean.slice(idx + 1) : clean;
}
