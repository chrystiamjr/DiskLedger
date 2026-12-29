import { describe, it, expect } from "vitest";
import {
  formatBinaryBytes,
  hasSharedApfsBlocks,
  sharedApfsBytes,
  shortenHomePath,
  inferHomeDirFromObservation,
  upsertAndSortObservations,
  splitObservations,
  formatQuarantineError,
  formatVolumeUsedPercent,
  formatAgeDays,
  formatElapsed,
  pathsOverlap,
  hasOverlappingPaths,
  toggleNonOverlappingPath,
  pruneOverlappingPaths,
  breadcrumbLabel,
  filterByMinAgeDays,
  filterByMinDisplayMiB,
  formatCategoryLabel,
  formatRiskLabel,
  formatActionModeLabel,
  formatStatusShort,
  formatStagedAt,
  formatSnapshotDate,
  formatObservationHint,
  isCriticalProtected,
  isMeaningfullySparse,
  isVirtualDiskItem,
  getCriticalWarning,
  getGuidedCommands,
  getAiModelNotice,
  getRuntimeNotice
} from "./format";
import type { Observation } from "./types";

function makeObs(overrides: Partial<Observation> & { path: string }): Observation {
  const { path, ...rest } = overrides;
  return {
    id: `directory:${path}`,
    path,
    displayPath: path,
    kind: "directory",
    status: "complete",
    category: "cache_location",
    risk: "medium",
    reviewPriority: 0,
    actionMode: "quarantine",
    eligible: true,
    hint: "Inspect cached packages",
    guidedCommand: "",
    detail: "",
    allocatedBytes: 1024 * 1024,
    logicalBytes: null,
    hardLinks: 0,
    app: "",
    modTimeUnix: 0,
    canDrill: true,
    ...rest
  };
}

describe("formatBinaryBytes", () => {
  it("formats null as pending dash and bytes in binary units", () => {
    expect(formatBinaryBytes(null)).toBe("—");
    expect(formatBinaryBytes(undefined)).toBe("—");
    expect(formatBinaryBytes(-1)).toBe("—");
    expect(formatBinaryBytes(0)).toBe("0 B");
    expect(formatBinaryBytes(512)).toBe("512 B");
    expect(formatBinaryBytes(1024)).toBe("1,0 KiB");
    expect(formatBinaryBytes(1024 * 1024 * 1024)).toBe("1,0 GiB");
    expect(formatBinaryBytes(256 * 1024 * 1024)).toBe("256,0 MiB");
    expect(formatBinaryBytes(1.5 * 1024 * 1024 * 1024 * 1024)).toBe("1,5 TiB");
  });
});

describe("shortenHomePath", () => {
  it("replaces home prefix with ~", () => {
    expect(shortenHomePath("/Users/alice/.gradle/caches", "/Users/alice")).toBe("~/.gradle/caches");
    expect(shortenHomePath("/Users/alice", "/Users/alice")).toBe("~");
    expect(shortenHomePath("/Users/alice/.gradle/caches", "/Users/alice/")).toBe("~/.gradle/caches");
  });

  it("does not replace partial sibling prefixes or non-home paths", () => {
    expect(shortenHomePath("/Users/alice2/.gradle", "/Users/alice")).toBe("/Users/alice2/.gradle");
    expect(shortenHomePath("/Applications", "/Users/alice")).toBe("/Applications");
    expect(shortenHomePath("/Users/alice/Downloads", "")).toBe("/Users/alice/Downloads");
  });
});

describe("upsertAndSortObservations", () => {
  it("sorts by reviewPriority asc, then allocatedBytes desc, then path asc", () => {
    let list: Observation[] = [];
    list = upsertAndSortObservations(
      list,
      makeObs({ path: "/Users/alice/Downloads", reviewPriority: 1, allocatedBytes: 5000 })
    );
    list = upsertAndSortObservations(
      list,
      makeObs({ path: "/Users/alice/.npm/_cacache", reviewPriority: 0, allocatedBytes: 1000 })
    );
    list = upsertAndSortObservations(
      list,
      makeObs({ path: "/Users/alice/.gradle/caches", reviewPriority: 0, allocatedBytes: 4000 })
    );
    list = upsertAndSortObservations(
      list,
      makeObs({ path: "/Users/alice/Workspace", reviewPriority: 2, allocatedBytes: 9000 })
    );

    expect(list.map((o) => o.path)).toEqual([
      "/Users/alice/.gradle/caches",
      "/Users/alice/.npm/_cacache",
      "/Users/alice/Downloads",
      "/Users/alice/Workspace"
    ]);
  });

  it("deduplicates by path when retrying an incomplete area", () => {
    const initial = [
      makeObs({
        path: "/Users/alice/Workspace",
        status: "timeout",
        allocatedBytes: null,
        reviewPriority: 2
      }),
      makeObs({
        path: "/Users/alice/.gradle/caches",
        status: "complete",
        allocatedBytes: 2048,
        reviewPriority: 0
      })
    ];

    const updated = upsertAndSortObservations(
      initial,
      makeObs({
        path: "/Users/alice/Workspace",
        status: "complete",
        allocatedBytes: 8192,
        reviewPriority: 2
      })
    );

    expect(updated).toHaveLength(2);
    const ws = updated.find((o) => o.path === "/Users/alice/Workspace");
    expect(ws?.status).toBe("complete");
    expect(ws?.allocatedBytes).toBe(8192);
  });
});

describe("splitObservations", () => {
  it("separates measured observations from timeout and permission_denied items", () => {
    const items = [
      makeObs({ path: "/a", status: "complete", allocatedBytes: 500 }),
      makeObs({ path: "/b", status: "timeout", allocatedBytes: null }),
      makeObs({ path: "/c", status: "permission_denied", allocatedBytes: null }),
      makeObs({ path: "/d", status: "partial", allocatedBytes: 300 }),
      makeObs({ path: "/e", status: "not_scanned", allocatedBytes: null })
    ];

    const { measured, attention } = splitObservations(items);
    expect(measured.map((o) => o.path)).toEqual(["/a", "/d"]);
    expect(attention.map((o) => o.path)).toEqual(["/b", "/c", "/e"]);
  });
});

describe("formatQuarantineError", () => {
  it("translates ErrDestinationExists clearly without overwriting", () => {
    const msg = formatQuarantineError(new Error("restore destination already exists: /Users/alice/.npm"));
    expect(msg).toContain("já existe");
    expect(msg).toContain("sobrescrito");
  });

  it("translates ErrCrossDevice and ErrNotEligible cleanly", () => {
    expect(formatQuarantineError("cross-device move is not supported for quarantine")).toContain("mesmo volume");
    expect(formatQuarantineError("path is not eligible for quarantine")).toContain("elegível");
  });
});

describe("formatVolumeUsedPercent", () => {
  it("computes clamped percentage", () => {
    expect(formatVolumeUsedPercent(0, 0)).toBe(0);
    expect(formatVolumeUsedPercent(80, 100)).toBe(80);
    expect(formatVolumeUsedPercent(120, 100)).toBe(100);
  });
});

describe("inferHomeDirFromObservation", () => {
  it("infers home directory from ~ displayPath", () => {
    const obs = makeObs({
      path: "/Users/alice/.gradle/caches",
      displayPath: "~/.gradle/caches"
    });
    expect(inferHomeDirFromObservation(obs)).toBe("/Users/alice");
  });

  it("returns empty string for non-home paths", () => {
    const obs = makeObs({ path: "/Applications", displayPath: "/Applications" });
    expect(inferHomeDirFromObservation(obs)).toBe("");
  });
});

describe("formatAgeDays and formatElapsed", () => {
  it("formats age in days and elapsed durations", () => {
    const now = Date.UTC(2026, 11, 14, 12, 0, 0);
    expect(formatAgeDays(0, now)).toBe("");
    expect(formatAgeDays(Math.floor(now / 1000) - 3600, now)).toBe("hoje");
    expect(formatAgeDays(Math.floor(now / 1000) - 86400, now)).toBe("há 1 dia");
    expect(formatAgeDays(Math.floor(now / 1000) - 86400 * 19, now)).toBe("há 19 dias");
    expect(formatElapsed(450)).toBe("450 ms");
    expect(formatElapsed(2350)).toBe("2,4 s");
  });
});

describe("path overlap helpers", () => {
  it("detects identical and ancestor/descendant overlaps without matching sibling prefixes", () => {
    expect(pathsOverlap("/Users/alice/.gradle/caches", "/Users/alice/.gradle/caches")).toBe(true);
    expect(
      pathsOverlap("/Users/alice/.gradle/caches", "/Users/alice/.gradle/caches/modules-2/big.jar")
    ).toBe(true);
    expect(
      pathsOverlap("/Users/alice/.gradle/caches/modules-2/big.jar", "/Users/alice/.gradle/caches")
    ).toBe(true);
    expect(
      pathsOverlap("/Users/alice/.gradle/caches/", "/Users/alice/.gradle/caches/a.bin")
    ).toBe(true);
    expect(
      pathsOverlap("/Users/alice/.gradle/caches", "/Users/alice/.gradle/caches-old")
    ).toBe(false);
    expect(pathsOverlap("/Users/alice/.npm", "/Users/alice/.gradle")).toBe(false);
  });

  it("reports whether a collection contains overlapping paths", () => {
    expect(hasOverlappingPaths(["/a/b", "/a/c"])).toBe(false);
    expect(hasOverlappingPaths(["/a/b", "/a/b/c.bin"])).toBe(true);
  });

  it("deselects checked descendants when selecting a parent and vice versa", () => {
    const start = new Set([
      "/Users/alice/.gradle/caches/modules-2/a.jar",
      "/Users/alice/.gradle/caches/modules-2/b.jar",
      "/Users/alice/.npm/_cacache"
    ]);

    const selectParent = toggleNonOverlappingPath(start, "/Users/alice/.gradle/caches", true);
    expect([...selectParent.next].sort()).toEqual([
      "/Users/alice/.gradle/caches",
      "/Users/alice/.npm/_cacache"
    ]);
    expect(selectParent.deselected.sort()).toEqual([
      "/Users/alice/.gradle/caches/modules-2/a.jar",
      "/Users/alice/.gradle/caches/modules-2/b.jar"
    ]);

    const selectChild = toggleNonOverlappingPath(
      selectParent.next,
      "/Users/alice/.gradle/caches/modules-2/a.jar",
      true
    );
    expect([...selectChild.next].sort()).toEqual([
      "/Users/alice/.gradle/caches/modules-2/a.jar",
      "/Users/alice/.npm/_cacache"
    ]);
    expect(selectChild.deselected).toEqual(["/Users/alice/.gradle/caches"]);

    const uncheck = toggleNonOverlappingPath(
      selectChild.next,
      "/Users/alice/.gradle/caches/modules-2/a.jar",
      false
    );
    expect([...uncheck.next]).toEqual(["/Users/alice/.npm/_cacache"]);
    expect(uncheck.deselected).toEqual([]);
  });

  it("prunes overlapping paths keeping top-level ancestors", () => {
    const pruned = pruneOverlappingPaths([
      "/Users/alice/.gradle/caches/modules-2/big.jar",
      "/Users/alice/.gradle/caches",
      "/Users/alice/.npm/_cacache",
      "/Users/alice/.gradle/caches/transforms-4/file.dex"
    ]);
    expect(pruned.sort()).toEqual([
      "/Users/alice/.gradle/caches",
      "/Users/alice/.npm/_cacache"
    ]);
  });
});

describe("breadcrumbLabel", () => {
  it("extracts concise leaf folder names while preserving root and home", () => {
    expect(
      breadcrumbLabel("/Users/alice/Library/Containers/com.docker.docker/Data/vms", "/Users/alice")
    ).toBe("vms");
    expect(breadcrumbLabel("/Users/alice", "/Users/alice")).toBe("~");
    expect(breadcrumbLabel("/", "/Users/alice")).toBe("/");
  });
});

describe("filterByMinDisplayMiB", () => {
  it("hides only measured items below threshold when minDisplayMiB > 0", () => {
    const small = makeObs({ path: "/a", allocatedBytes: 5 * 1024 * 1024 });
    const big = makeObs({ path: "/b", allocatedBytes: 200 * 1024 * 1024 });
    const res = filterByMinDisplayMiB([small, big], 50);
    expect(res.visible.map((x) => x.path)).toEqual(["/b"]);
    expect(res.hiddenCount).toBe(1);
    expect(filterByMinDisplayMiB([small, big], 0).hiddenCount).toBe(0);
  });
});

describe("isCriticalProtected and getCriticalWarning", () => {
  it("flags Docker.raw and Docker container as critical with explicit explanation", () => {
    const dockerRaw = makeObs({
      path: "/Users/alice/Library/Containers/com.docker.docker/Data/vms/0/data/Docker.raw",
      kind: "file",
      category: "virtual_disk",
      risk: "high",
      actionMode: "guided",
      eligible: false,
      canDrill: false
    });
    expect(isCriticalProtected(dockerRaw)).toBe(true);
    const warn = getCriticalWarning(dockerRaw);
    expect(warn?.title).toContain("Docker");
    expect(warn?.reason).toContain("disco virtual");
    expect(warn?.safeAlternative).toContain("docker system df");
  });

  it("flags system, .git, backups, and qcow2 as critical while ignoring eligible caches and apps", () => {
    const sys = makeObs({ path: "/System", category: "system", actionMode: "readonly", eligible: false });
    const git = makeObs({ path: "/Users/alice/repo/.git", category: "repository_metadata", actionMode: "readonly", eligible: false });
    const bkp = makeObs({ path: "/Users/alice/Backups", category: "backups", actionMode: "readonly", eligible: false });
    const vm = makeObs({ path: "/Users/alice/vm/disk.qcow2", category: "virtual_disk", actionMode: "readonly", eligible: false });
    const cache = makeObs({ path: "/Users/alice/.gradle/caches", category: "cache_location", actionMode: "quarantine", eligible: true });
    const apps = makeObs({ path: "/Applications", category: "applications", actionMode: "guided", eligible: false });

    expect(isCriticalProtected(sys)).toBe(true);
    expect(getCriticalWarning(sys)?.title).toContain("macOS");
    expect(isCriticalProtected(git)).toBe(true);
    expect(getCriticalWarning(git)?.title).toContain("Git");
    expect(isCriticalProtected(bkp)).toBe(true);
    expect(getCriticalWarning(bkp)?.title).toContain("Backup");
    expect(isCriticalProtected(vm)).toBe(true);
    expect(getCriticalWarning(vm)?.title).toContain("Disco virtual");

    expect(isCriticalProtected(cache)).toBe(false);
    expect(getCriticalWarning(cache)).toBeNull();
    expect(isCriticalProtected(apps)).toBe(false);
    expect(getCriticalWarning(apps)).toBeNull();
  });
});

describe("label and timestamp formatters", () => {
  it("formats all storage category, risk, action mode, and status labels", () => {
    expect(formatCategoryLabel("virtual_disk")).toBe("Disco virtual");
    expect(formatCategoryLabel("simulators")).toBe("Simuladores Xcode");
    expect(formatCategoryLabel("ai_models")).toBe("Modelos de IA / LLM");
    expect(formatCategoryLabel("developer_tools")).toBe("Ferramentas de desenvolvimento");
    expect(formatCategoryLabel("cache_location")).toBe("Cache");
    expect(formatCategoryLabel("development_artifacts")).toBe("Artefatos de build");
    expect(formatCategoryLabel("possible_dump")).toBe("Dump .hprof");
    expect(formatCategoryLabel("applications")).toBe("Aplicativos");
    expect(formatCategoryLabel("personal_files")).toBe("Arquivos pessoais");
    expect(formatCategoryLabel("backups")).toBe("Backups");
    expect(formatCategoryLabel("repository_metadata")).toBe("Metadados de repositório (.git)");
    expect(formatCategoryLabel("system")).toBe("Sistema");
    expect(formatCategoryLabel("unknown")).toBe("Área de armazenamento");

    expect(formatRiskLabel("high")).toBe("Alto");
    expect(formatRiskLabel("medium")).toBe("Médio");
    expect(formatRiskLabel("low")).toBe("Baixo");
    expect(formatRiskLabel("")).toBe("—");

    expect(formatActionModeLabel("quarantine")).toBe("Quarentena");
    expect(formatActionModeLabel("guided")).toBe("Guiado");
    expect(formatActionModeLabel("readonly")).toBe("Somente leitura");
    expect(formatActionModeLabel("")).toBe("—");

    expect(formatStatusShort("timeout")).toBe("timeout");
    expect(formatStatusShort("permission_denied")).toBe("sem permissão");
    expect(formatStatusShort("not_scanned")).toBe("não escaneado");
    expect(formatStatusShort("cancelled")).toBe("cancelado");
    expect(formatStatusShort("partial")).toBe("parcial");
    expect(formatStatusShort("skipped_symlink")).toBe("symlink");
    expect(formatStatusShort("skipped_mount")).toBe("outro volume");
    expect(formatStatusShort("duplicate_hardlink")).toBe("hard link");
    expect(formatStatusShort("complete")).toBe("concluído");
  });

  it("formats stagedAt timestamps and handles empty/invalid values", () => {
    const now = Date.UTC(2026, 11, 16, 15, 0, 0);
    expect(formatStagedAt("", now)).toBe("—");
    expect(formatStagedAt("not-a-date", now)).toBe("not-a-date");
    expect(formatStagedAt(new Date(now - 20_000).toISOString(), now)).toBe("agora");
    const older = formatStagedAt("2026-12-15T12:30:00Z", now);
    expect(older).toMatch(/\d{2}\/\d{2}/);
  });

  it("formats values in en-US and translates observation hintKey with fallback", () => {
    const now = Date.UTC(2026, 11, 16, 15, 0, 0);
    expect(formatBinaryBytes(1024 * 1024 * 1024, "en-US")).toBe("1.0 GiB");
    expect(formatElapsed(2350, "en-US")).toBe("2.4 s");
    expect(formatAgeDays(Math.floor(now / 1000) - 86400 * 3, now, "en-US")).toBe("3 days ago");
    expect(formatCategoryLabel("virtual_disk", "en-US")).toBe("Virtual disk");
    expect(formatRiskLabel("high", "en-US")).toBe("High");
    expect(formatActionModeLabel("quarantine", "en-US")).toBe("Quarantine");
    expect(formatStatusShort("permission_denied", "en-US")).toBe("no access");
    expect(formatQuarantineError("restore destination already exists", "en-US")).toContain("already exists");
    expect(
      formatObservationHint({ hint: "Fallback", hintKey: "hint.gradle_caches" }, "pt-BR")
    ).toBe("Inspecionar caches de build e dependências");
    expect(
      formatObservationHint({ hint: "Fallback", hintKey: "hint.gradle_caches" }, "en-US")
    ).toBe("Inspect build and dependency caches");
    expect(formatObservationHint({ hint: "Custom hint" }, "en-US")).toBe("Custom hint");
  });
});

describe("formatSnapshotDate", () => {
  it("returns empty string for zero, negative, or non-finite timestamps", () => {
    expect(formatSnapshotDate(0, "en-US")).toBe("");
    expect(formatSnapshotDate(0, "pt-BR")).toBe("");
    expect(formatSnapshotDate(-100, "en-US")).toBe("");
    expect(formatSnapshotDate(Number.NaN, "pt-BR")).toBe("");
  });

  it("formats valid unix timestamps in en-US and pt-BR", () => {
    const unix = Math.floor(Date.UTC(2026, 11, 18, 15, 30, 0) / 1000);
    const expectedEn = new Intl.DateTimeFormat("en-US", {
      day: "2-digit",
      month: "2-digit",
      year: "numeric",
      hour: "2-digit",
      minute: "2-digit"
    }).format(new Date(unix * 1000));
    const expectedPt = new Intl.DateTimeFormat("pt-BR", {
      day: "2-digit",
      month: "2-digit",
      year: "numeric",
      hour: "2-digit",
      minute: "2-digit"
    }).format(new Date(unix * 1000));

    expect(formatSnapshotDate(unix, "en-US")).toBe(expectedEn);
    expect(formatSnapshotDate(unix, "pt-BR")).toBe(expectedPt);
    expect(formatSnapshotDate(unix)).toBe(expectedPt);
    expect(formatSnapshotDate(unix, "en-US")).toContain("2026");
    expect(formatSnapshotDate(unix, "pt-BR")).toContain("2026");
  });
});

describe("APFS shared block helpers", () => {
  it("detects when privateBytes is strictly smaller than allocatedBytes", () => {
    expect(hasSharedApfsBlocks({ allocatedBytes: 1024, privateBytes: 0 })).toBe(true);
    expect(hasSharedApfsBlocks({ allocatedBytes: 1024, privateBytes: 512 })).toBe(true);
    expect(hasSharedApfsBlocks({ allocatedBytes: 1024, privateBytes: 1024 })).toBe(false);
    expect(hasSharedApfsBlocks({ allocatedBytes: 1024, privateBytes: null })).toBe(false);
    expect(hasSharedApfsBlocks({ allocatedBytes: 1024, privateBytes: undefined })).toBe(false);
    expect(hasSharedApfsBlocks({ allocatedBytes: null, privateBytes: 0 })).toBe(false);
    expect(hasSharedApfsBlocks({ allocatedBytes: 0, privateBytes: 0 })).toBe(false);
    expect(hasSharedApfsBlocks({ allocatedBytes: 1024, privateBytes: -1 })).toBe(false);
  });

  it("computes shared APFS bytes safely", () => {
    expect(sharedApfsBytes({ allocatedBytes: 1024, privateBytes: 0 })).toBe(1024);
    expect(sharedApfsBytes({ allocatedBytes: 1024, privateBytes: 256 })).toBe(768);
    expect(sharedApfsBytes({ allocatedBytes: 1024, privateBytes: 1024 })).toBe(0);
    expect(sharedApfsBytes({ allocatedBytes: 1024, privateBytes: null })).toBe(0);
  });
});

describe("AI/LLM guided commands and guardrail notices", () => {
  it("extracts deduplicated guided commands with fallback to guidedCommand", () => {
    expect(
      getGuidedCommands({
        guidedCommand: "hf cache ls",
        guidedCommands: ["hf cache ls", " hf cache rm --dry-run ", "hf cache ls", ""]
      })
    ).toEqual(["hf cache ls", "hf cache rm --dry-run"]);

    expect(
      getGuidedCommands({
        guidedCommand: "docker system df"
      })
    ).toEqual(["docker system df"]);

    expect(
      getGuidedCommands({
        guidedCommand: ""
      })
    ).toEqual([]);
  });

  it("returns Hugging Face Hub danger notice and Ollama launchctl notices in pt-BR and en-US", () => {
    const hfNotice = getAiModelNotice(
      {
        category: "ai_models",
        hintKey: "hint.ai_huggingface",
        path: "/Users/alice/.cache/huggingface/hub"
      },
      "pt-BR"
    );
    expect(hfNotice?.severity).toBe("danger");
    expect(hfNotice?.title).toContain("Hugging Face Hub");
    expect(hfNotice?.safeAlternative).toContain("hf cache rm --dry-run");

    const hfByPath = getAiModelNotice(
      {
        category: "ai_models",
        path: "/Users/alice/.cache/huggingface/hub/models--demo"
      },
      "en-US"
    );
    expect(hfByPath?.severity).toBe("danger");
    expect(hfByPath?.title).toContain("never partially quarantine");

    const ollamaOverride = getAiModelNotice(
      {
        category: "ai_models",
        hintKey: "hint.ai_ollama_override",
        path: "/Volumes/Data/ollama-models"
      },
      "en-US"
    );
    expect(ollamaOverride?.severity).toBe("warn");
    expect(ollamaOverride?.reason).toContain("launchctl setenv OLLAMA_MODELS");

    const ollamaDefault = getAiModelNotice(
      {
        category: "ai_models",
        hintKey: "hint.ai_ollama",
        path: "/Users/alice/.ollama/models"
      },
      "pt-BR"
    );
    expect(ollamaDefault?.severity).toBe("warn");
    expect(ollamaDefault?.reason).toContain("launchctl setenv");

    expect(
      getAiModelNotice({
        category: "ai_models",
        hintKey: "hint.ai_lmstudio",
        path: "/Users/alice/.lmstudio/models"
      })
    ).toBeNull();

    expect(
      getAiModelNotice({
        category: "cache_location",
        hintKey: "hint.ai_huggingface",
        path: "/Users/alice/.cache/other"
      })
    ).toBeNull();
  });
});

describe("Container runtimes (Docker, OrbStack, Colima/Lima) and Xcode notices", () => {
  it("distinguishes VM disks from ~/OrbStack 0-byte virtual mount", () => {
    const orbDisk = makeObs({
      path: "/Users/alice/Library/Group Containers/HUAQ24HBR6.dev.orbstack/data/data.img",
      kind: "file",
      category: "virtual_disk",
      actionMode: "guided",
      eligible: false,
      hintKey: "hint.orbstack_disk"
    });
    const orbMount = makeObs({
      path: "/Users/alice/OrbStack",
      kind: "mount",
      status: "skipped_mount",
      category: "virtual_disk",
      actionMode: "readonly",
      eligible: false,
      allocatedBytes: 0,
      logicalBytes: 0,
      hintKey: "hint.orbstack_mount"
    });
    const colimaDisk = makeObs({
      path: "/Users/alice/.colima/_lima/default/diffdisk",
      kind: "file",
      category: "virtual_disk",
      actionMode: "guided",
      eligible: false,
      hintKey: "hint.colima_disk"
    });

    expect(isVirtualDiskItem(orbDisk)).toBe(true);
    expect(isCriticalProtected(orbDisk)).toBe(true);
    const orbWarnPt = getCriticalWarning(orbDisk, "pt-BR");
    expect(orbWarnPt?.title).toContain("OrbStack");
    expect(orbWarnPt?.reason).toContain("8 TB");
    const orbWarnEn = getCriticalWarning(orbDisk, "en-US");
    expect(orbWarnEn?.reason).toContain("8 TB");

    expect(isVirtualDiskItem(orbMount)).toBe(false);
    expect(isCriticalProtected(orbMount)).toBe(false);
    expect(getCriticalWarning(orbMount, "pt-BR")).toBeNull();
    const mountNotice = getRuntimeNotice(orbMount, "pt-BR");
    expect(mountNotice?.severity).toBe("warn");
    expect(mountNotice?.title).toContain("0 B");
    expect(mountNotice?.reason).toContain("~/OrbStack");
    const mountNoticeEn = getRuntimeNotice(
      { category: "virtual_disk", kind: "mount", path: "/Users/alice/OrbStack" },
      "en-US"
    );
    expect(mountNoticeEn?.severity).toBe("warn");
    expect(mountNoticeEn?.reason).toContain("0 bytes");

    expect(isVirtualDiskItem(colimaDisk)).toBe(true);
    expect(isCriticalProtected(colimaDisk)).toBe(true);
    const colimaWarn = getCriticalWarning(colimaDisk, "en-US");
    expect(colimaWarn?.title).toContain("Colima");
    expect(colimaWarn?.reason).toContain("diffdisk");
    expect(colimaWarn?.safeAlternative).toContain("colima delete");
  });

  it("returns guided runtime notices for Xcode DerivedData and CoreSimulator", () => {
    const derivedNotice = getRuntimeNotice(
      {
        category: "developer_tools",
        kind: "directory",
        hintKey: "hint.xcode_derived_data",
        path: "/Users/alice/Library/Developer/Xcode/DerivedData"
      },
      "pt-BR"
    );
    expect(derivedNotice?.severity).toBe("info");
    expect(derivedNotice?.title).toContain("DerivedData");
    expect(derivedNotice?.safeAlternative).toContain("du -sh");

    const simNotice = getRuntimeNotice(
      {
        category: "simulators",
        kind: "directory",
        hintKey: "hint.simulators",
        path: "/Users/alice/Library/Developer/CoreSimulator"
      },
      "en-US"
    );
    expect(simNotice?.severity).toBe("info");
    expect(simNotice?.safeAlternative).toContain("xcrun simctl delete unavailable");

    expect(
      getRuntimeNotice({
        category: "cache_location",
        kind: "directory",
        path: "/Users/alice/.npm/_cacache"
      })
    ).toBeNull();
  });

  it("only flags sparse notice when logical and allocated sizes visibly differ", () => {
    // 3.04 GiB vs 3.04 GiB + 1 MiB both format to "3,0 GiB" -> not meaningfully sparse
    const gib = 1024 ** 3;
    expect(
      isMeaningfullySparse({ allocatedBytes: 3 * gib + 40 * 1024 * 1024, logicalBytes: 3 * gib + 41 * 1024 * 1024 }, "pt-BR")
    ).toBe(false);
    // 8 TiB vs 6.5 MiB (OrbStack data.img.raw) -> meaningfully sparse
    expect(
      isMeaningfullySparse({ allocatedBytes: 6.5 * 1024 * 1024, logicalBytes: 8 * 1024 ** 4 }, "pt-BR")
    ).toBe(true);
    expect(isMeaningfullySparse({ allocatedBytes: null, logicalBytes: 1024 }, "en-US")).toBe(false);
    expect(isMeaningfullySparse({ allocatedBytes: 2048, logicalBytes: 1024 }, "en-US")).toBe(false);
  });
});

describe("Modern package stores, coding-agent worktrees, and age filter", () => {
  it("filters observations by minimum modification age in days", () => {
    const nowMs = Date.UTC(2026, 11, 29, 12, 0, 0);
    const daySec = 24 * 60 * 60;
    const nowSec = Math.floor(nowMs / 1000);

    const recent = makeObs({ path: "/Users/alice/.bun/install/cache", modTimeUnix: nowSec - 2 * daySec });
    const old35d = makeObs({ path: "/Users/alice/Library/Caches/uv", modTimeUnix: nowSec - 35 * daySec });
    const old120d = makeObs({ path: "/Users/alice/.codex/worktrees/w1/repo", modTimeUnix: nowSec - 120 * daySec });
    const unknownAge = makeObs({ path: "/Users/alice/Library/pnpm/store", modTimeUnix: 0 });

    const items = [recent, old35d, old120d, unknownAge];
    expect(filterByMinAgeDays(items, 0, nowMs)).toEqual({ visible: items, hiddenCount: 0 });
    expect(filterByMinAgeDays(items, -5, nowMs)).toEqual({ visible: items, hiddenCount: 0 });

    const res30 = filterByMinAgeDays(items, 30, nowMs);
    expect(res30.visible.map((i) => i.path)).toEqual([old35d.path, old120d.path]);
    expect(res30.hiddenCount).toBe(2);

    const res90 = filterByMinAgeDays(items, 90, nowMs);
    expect(res90.visible.map((i) => i.path)).toEqual([old120d.path]);
    expect(res90.hiddenCount).toBe(3);
  });

  it("returns Bun danger warning, worktree notices, and package store notices", () => {
    const bunNoticePt = getRuntimeNotice(
      { category: "cache_location", kind: "directory", hintKey: "hint.pkg_bun", path: "/Users/alice/.bun/install/cache" },
      "pt-BR"
    );
    expect(bunNoticePt?.severity).toBe("danger");
    expect(bunNoticePt?.reason).toContain("<cache>/links/");
    expect(bunNoticePt?.safeAlternative).toContain("bun pm cache prune --dry-run");

    const dirtyWt = getRuntimeNotice(
      { category: "development_artifacts", kind: "directory", hintKey: "hint.worktree_dirty", path: "/Users/alice/.claude/worktrees/wt" },
      "en-US"
    );
    expect(dirtyWt?.severity).toBe("danger");
    expect(dirtyWt?.reason).toContain("uncommitted");

    const unknownWt = getRuntimeNotice(
      { category: "development_artifacts", kind: "directory", hintKey: "hint.worktree_unknown", path: "/Users/alice/.codex/worktrees/w1/app" },
      "pt-BR"
    );
    expect(unknownWt?.severity).toBe("warn");

    const cleanWt = getRuntimeNotice(
      { category: "development_artifacts", kind: "directory", hintKey: "hint.worktree_clean", path: "/Users/alice/.codex/worktrees/w1/app" },
      "en-US"
    );
    expect(cleanWt?.severity).toBe("info");
    expect(cleanWt?.safeAlternative).toContain("git worktree remove");

    for (const hintKey of [
      "hint.pkg_uv",
      "hint.pkg_pnpm",
      "hint.pkg_cargo",
      "hint.pkg_cargo_target",
      "hint.pkg_go_cache",
      "hint.pkg_go_modcache",
      "hint.pkg_playwright",
      "hint.pkg_homebrew"
    ]) {
      const notice = getRuntimeNotice({ category: "cache_location", kind: "directory", hintKey, path: "/Users/alice/cache" }, "en-US");
      expect(notice?.severity).toBe("info");
      expect(notice?.safeAlternative).toContain("--dry-run");
    }
  });
});
