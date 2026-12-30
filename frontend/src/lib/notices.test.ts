import { describe, expect, it } from "vitest";
import {
  getGuidedCommands,
  isCriticalProtected,
  isVirtualDiskItem,
  resolveObservationNotice
} from "./notices";

describe("isVirtualDiskItem & isCriticalProtected", () => {
  it("honors authoritative backend flags first and falls back safely for legacy fixtures", () => {
    expect(
      isVirtualDiskItem({
        isVirtualDisk: true,
        category: "unknown",
        kind: "file"
      })
    ).toBe(true);
    expect(
      isVirtualDiskItem({
        isVirtualDisk: false,
        category: "virtual_disk",
        kind: "file"
      })
    ).toBe(false);
    expect(
      isVirtualDiskItem({
        category: "virtual_disk",
        kind: "mount",
        hintKey: "hint.orbstack_mount"
      })
    ).toBe(false);
    expect(
      isVirtualDiskItem({
        category: "virtual_disk",
        kind: "file"
      })
    ).toBe(true);

    expect(
      isCriticalProtected({
        criticalProtected: true,
        eligible: false,
        category: "unknown",
        kind: "directory"
      })
    ).toBe(true);
    expect(
      isCriticalProtected({
        eligible: true,
        category: "virtual_disk",
        kind: "file"
      })
    ).toBe(false);
    expect(
      isCriticalProtected({
        eligible: false,
        category: "virtual_disk",
        kind: "mount",
        hintKey: "hint.orbstack_mount"
      })
    ).toBe(false);
    expect(
      isCriticalProtected({
        eligible: false,
        category: "system",
        kind: "directory"
      })
    ).toBe(true);
  });
});

describe("resolveObservationNotice", () => {
  it("resolves backend noticeKey directly in pt-BR and en-US with optional safeAlternative", () => {
    const dockerPt = resolveObservationNotice(
      {
        noticeKey: "warn.docker",
        noticeSeverity: "danger",
        criticalProtected: true,
        eligible: false,
        category: "virtual_disk",
        kind: "file"
      },
      "pt-BR"
    );
    expect(dockerPt?.severity).toBe("danger");
    expect(dockerPt?.title).toContain("Docker");
    expect(dockerPt?.safeAlternative).toContain("docker");

    const gitEn = resolveObservationNotice(
      {
        noticeKey: "warn.git",
        criticalProtected: true,
        eligible: false,
        category: "repository_metadata",
        kind: "directory"
      },
      "en-US"
    );
    expect(gitEn?.severity).toBe("danger");
    expect(gitEn?.title).toContain("Git");
    expect(gitEn?.safeAlternative).toBeUndefined();

    const bun = resolveObservationNotice(
      {
        noticeKey: "warn.bun_cache",
        noticeSeverity: "danger",
        eligible: false,
        category: "cache_location",
        kind: "directory"
      },
      "en-US"
    );
    expect(bun?.severity).toBe("danger");
    expect(bun?.reason).toContain("<cache>/links/");

    const unknown = resolveObservationNotice(
      {
        noticeKey: "warn.does_not_exist",
        eligible: false,
        category: "unknown",
        kind: "directory"
      },
      "en-US"
    );
    expect(unknown).toBeNull();
  });

  it("supports hintKey and category fallbacks for legacy fixtures without noticeKey", () => {
    const hf = resolveObservationNotice(
      {
        eligible: false,
        category: "ai_models",
        kind: "directory",
        hintKey: "hint.ai_huggingface"
      },
      "en-US"
    );
    expect(hf?.severity).toBe("danger");
    expect(hf?.title).toContain("Hugging Face");

    const sim = resolveObservationNotice(
      {
        eligible: false,
        category: "simulators",
        kind: "directory"
      },
      "en-US"
    );
    expect(sim?.severity).toBe("info");
    expect(sim?.title).toContain("CoreSimulator");

    for (const category of ["virtual_disk", "system", "repository_metadata", "backups"] as const) {
      const notice = resolveObservationNotice(
        { eligible: false, category, kind: "directory" },
        "pt-BR"
      );
      expect(notice?.severity).toBe("danger");
    }

    expect(
      resolveObservationNotice({ eligible: true, category: "cache_location", kind: "directory" })
    ).toBeNull();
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
