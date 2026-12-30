import { describe, expect, it } from "vitest";
import {
  breadcrumbLabel,
  hasOverlappingPaths,
  inferHomeDirFromObservation,
  pathsOverlap,
  pruneOverlappingPaths,
  shortenHomePath,
  toggleNonOverlappingPath
} from "./paths";
import type { Observation } from "./types";

function makeObs(path: string, displayPath: string): Observation {
  return {
    id: `directory:${path}`,
    path,
    displayPath,
    kind: "directory",
    status: "complete",
    category: "cache_location",
    risk: "medium",
    reviewPriority: 0,
    actionMode: "quarantine",
    eligible: true,
    hint: "",
    guidedCommand: "",
    detail: "",
    allocatedBytes: 1024,
    logicalBytes: null,
    hardLinks: 0,
    app: "",
    modTimeUnix: 0,
    canDrill: true
  };
}

describe("shortenHomePath & inferHomeDirFromObservation", () => {
  it("shortens home paths without corrupting sibling prefixes", () => {
    expect(shortenHomePath("/Users/alice/.gradle/caches", "/Users/alice")).toBe("~/.gradle/caches");
    expect(shortenHomePath("/Users/alice", "/Users/alice")).toBe("~");
    expect(shortenHomePath("/Users/alice/.gradle/caches", "/Users/alice/")).toBe("~/.gradle/caches");
    expect(shortenHomePath("/Users/alice2/.gradle", "/Users/alice")).toBe("/Users/alice2/.gradle");
    expect(shortenHomePath("/Applications", "/Users/alice")).toBe("/Applications");
    expect(shortenHomePath("/Users/alice/Downloads", "")).toBe("/Users/alice/Downloads");
    expect(shortenHomePath("/Users/alice/Downloads", "/")).toBe("/Users/alice/Downloads");
  });

  it("infers home directory from ~ displayPath", () => {
    expect(inferHomeDirFromObservation(makeObs("/Users/alice/.cache", "~/.cache"))).toBe("/Users/alice");
    expect(inferHomeDirFromObservation(makeObs("/Users/alice", "~"))).toBe("/Users/alice");
    expect(inferHomeDirFromObservation(makeObs("/Applications", "/Applications"))).toBe("");
    expect(inferHomeDirFromObservation(makeObs("", ""))).toBe("");
  });
});

describe("path overlap algebra & breadcrumbLabel", () => {
  it("detects ancestor/descendant overlaps and ignores sibling prefixes", () => {
    expect(pathsOverlap("", "/a")).toBe(false);
    expect(pathsOverlap("/", "/a")).toBe(true);
    expect(pathsOverlap("/a", "/")).toBe(true);
    expect(pathsOverlap("/Users/alice/.gradle", "/Users/alice/.gradle")).toBe(true);
    expect(pathsOverlap("/Users/alice/.gradle", "/Users/alice/.gradle/caches")).toBe(true);
    expect(pathsOverlap("/Users/alice/.gradle/caches", "/Users/alice/.gradle")).toBe(true);
    expect(pathsOverlap("/Users/alice/.gradle", "/Users/alice/.gradle-old")).toBe(false);

    expect(hasOverlappingPaths(["/a/b", "/a/c"])).toBe(false);
    expect(hasOverlappingPaths(["/a/b", "/a/b/c"])).toBe(true);
  });

  it("toggles non-overlapping paths and prunes descendants", () => {
    const start = new Set(["/a/b/c", "/a/b/d", "/x"]);
    const parent = toggleNonOverlappingPath(start, "/a/b", true);
    expect([...parent.next].sort()).toEqual(["/a/b", "/x"]);
    expect(parent.deselected.sort()).toEqual(["/a/b/c", "/a/b/d"]);

    const unchecked = toggleNonOverlappingPath(parent.next, "/a/b", false);
    expect([...unchecked.next]).toEqual(["/x"]);

    expect(pruneOverlappingPaths(["/a/b/c", "/a/b", "/x", "/a/b/d"]).sort()).toEqual(["/a/b", "/x"]);
  });

  it("extracts concise breadcrumb labels", () => {
    expect(breadcrumbLabel("/Users/alice/Library/Caches", "/Users/alice")).toBe("Caches");
    expect(breadcrumbLabel("/Users/alice", "/Users/alice")).toBe("~");
    expect(breadcrumbLabel("/", "/Users/alice")).toBe("/");
  });
});
