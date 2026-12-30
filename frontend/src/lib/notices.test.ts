import { describe, expect, it } from "vitest";
import {
  getGuidedCommands,
  isCriticalProtected,
  isVirtualDiskItem,
  resolveObservationNotice
} from "./notices";

describe("isVirtualDiskItem & isCriticalProtected", () => {
  it("trusts only authoritative backend policy flags", () => {
    expect(isVirtualDiskItem({ isVirtualDisk: true })).toBe(true);
    expect(isVirtualDiskItem({ isVirtualDisk: false })).toBe(false);
    expect(isVirtualDiskItem({})).toBe(false);

    expect(isCriticalProtected({ criticalProtected: true })).toBe(true);
    expect(isCriticalProtected({ criticalProtected: false })).toBe(false);
    expect(isCriticalProtected({})).toBe(false);
  });
});

describe("resolveObservationNotice", () => {
  it("resolves backend noticeKey directly in pt-BR and en-US with optional safeAlternative", () => {
    const dockerPt = resolveObservationNotice(
      {
        noticeKey: "warn.docker",
        noticeSeverity: "danger",
        criticalProtected: true
      },
      "pt-BR"
    );
    expect(dockerPt?.severity).toBe("danger");
    expect(dockerPt?.title).toContain("Docker");
    expect(dockerPt?.safeAlternative).toContain("docker");

    const gitEn = resolveObservationNotice(
      {
        noticeKey: "warn.git",
        criticalProtected: true
      },
      "en-US"
    );
    expect(gitEn?.severity).toBe("danger");
    expect(gitEn?.title).toContain("Git");
    expect(gitEn?.safeAlternative).toBeUndefined();

    const pkgInfo = resolveObservationNotice(
      {
        noticeKey: "warn.pkg_store",
        criticalProtected: false
      },
      "en-US"
    );
    expect(pkgInfo?.severity).toBe("info");

    const bun = resolveObservationNotice(
      {
        noticeKey: "warn.bun_cache",
        noticeSeverity: "danger",
        criticalProtected: false
      },
      "en-US"
    );
    expect(bun?.severity).toBe("danger");
    expect(bun?.reason).toContain("<cache>/links/");

    const unknown = resolveObservationNotice(
      {
        noticeKey: "warn.does_not_exist",
        criticalProtected: false
      },
      "en-US"
    );
    expect(unknown).toBeNull();
  });

  it("returns null when backend emits no noticeKey (single safety authority)", () => {
    expect(resolveObservationNotice({ criticalProtected: false })).toBeNull();
    expect(resolveObservationNotice({ criticalProtected: true })).toBeNull();
  });
});

describe("getGuidedCommands", () => {
  it("deduplicates guidedCommands and falls back to guidedCommand", () => {
    expect(
      getGuidedCommands({
        guidedCommand: "ollama list",
        guidedCommands: ["ollama list", " ollama rm <model> ", "ollama list", ""]
      })
    ).toEqual(["ollama list", "ollama rm <model>"]);
    expect(getGuidedCommands({ guidedCommand: "hf cache ls" })).toEqual(["hf cache ls"]);
    expect(getGuidedCommands({ guidedCommand: "" })).toEqual([]);
  });
});
