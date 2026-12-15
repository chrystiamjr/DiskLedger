import { describe, expect, it } from "vitest";
import {
  createRetryOrigin,
  resolveRetryObservationTarget,
  shouldCancelOnNavigateOverview
} from "./scanState";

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

    expect(
      resolveRetryObservationTarget(origin, "/Users/a/.cache", "/Users/a/.cache", [])
    ).toBe("overview");
    expect(
      resolveRetryObservationTarget(
        origin,
        "/Users/a/.cache",
        "/Users/a/.cache",
        ["/Users/a/Downloads"]
      )
    ).toBe("overview");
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

    // Navigated back to overview before retry completed -> ignore instead of polluting overview.
    expect(
      resolveRetryObservationTarget(
        origin,
        "/Users/a/Workspace/app/node_modules",
        "/Users/a/Workspace/app/node_modules",
        []
      )
    ).toBe("ignore");

    // Drilled to another directory -> ignore instead of polluting sibling directory.
    expect(
      resolveRetryObservationTarget(
        origin,
        "/Users/a/Workspace/app/node_modules",
        "/Users/a/Workspace/app/node_modules",
        ["/Users/a/Workspace"]
      )
    ).toBe("ignore");
  });

  it("ignores mismatched paths or missing retry state", () => {
    const origin = createRetryOrigin([]);
    expect(
      resolveRetryObservationTarget(origin, "/Users/a/.cache", "/Users/a/.yarn", [])
    ).toBe("ignore");
    expect(
      resolveRetryObservationTarget(origin, null, "/Users/a/.cache", [])
    ).toBe("ignore");
    expect(
      resolveRetryObservationTarget(null, "/Users/a/.cache", "/Users/a/.cache", [])
    ).toBe("ignore");
  });
});
