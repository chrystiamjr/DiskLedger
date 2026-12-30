import { catalogs, translate, type MessageKey } from "./i18n";
import type { Locale, Observation } from "./types";

export interface ObservationNotice {
  severity: "info" | "warn" | "danger";
  title: string;
  reason: string;
  safeAlternative?: string;
}

const HINT_TO_NOTICE: Record<
  string,
  { key: string; severity: ObservationNotice["severity"] }
> = {
  "hint.docker_disk": { key: "warn.docker", severity: "danger" },
  "hint.orbstack_disk": { key: "warn.orbstack", severity: "danger" },
  "hint.orbstack_mount": { key: "warn.orbstack_mount", severity: "warn" },
  "hint.colima_disk": { key: "warn.colima", severity: "danger" },
  "hint.lima_disk": { key: "warn.colima", severity: "danger" },
  "hint.ai_huggingface": { key: "warn.hf_hub", severity: "danger" },
  "hint.ai_ollama_override": { key: "warn.ollama_override", severity: "warn" },
  "hint.ai_ollama": { key: "warn.ollama_gui", severity: "warn" },
  "hint.pkg_bun": { key: "warn.bun_cache", severity: "danger" },
  "hint.worktree_dirty": { key: "warn.worktree_dirty", severity: "danger" },
  "hint.worktree_unknown": { key: "warn.worktree_unknown", severity: "warn" },
  "hint.worktree_clean": { key: "warn.worktree_clean", severity: "info" },
  "hint.pkg_uv": { key: "warn.pkg_store", severity: "info" },
  "hint.pkg_pnpm": { key: "warn.pkg_store", severity: "info" },
  "hint.pkg_cargo": { key: "warn.pkg_store", severity: "info" },
  "hint.pkg_cargo_target": { key: "warn.pkg_store", severity: "info" },
  "hint.pkg_go_cache": { key: "warn.pkg_store", severity: "info" },
  "hint.pkg_go_modcache": { key: "warn.pkg_store", severity: "info" },
  "hint.pkg_playwright": { key: "warn.pkg_store", severity: "info" },
  "hint.pkg_homebrew": { key: "warn.pkg_store", severity: "info" },
  "hint.xcode_derived_data": { key: "warn.xcode_derived", severity: "info" },
  "hint.simulators": { key: "warn.xcode_simulators", severity: "info" },
  "hint.simulators_runtimes": { key: "warn.xcode_simulators", severity: "info" }
};

export function isVirtualDiskItem(
  obs: Pick<Observation, "isVirtualDisk" | "category" | "kind" | "hintKey">
): boolean {
  if (typeof obs.isVirtualDisk === "boolean") {
    return obs.isVirtualDisk;
  }
  return (
    obs.category === "virtual_disk" &&
    obs.kind !== "mount" &&
    obs.hintKey !== "hint.orbstack_mount"
  );
}

export function isCriticalProtected(
  obs: Pick<Observation, "criticalProtected" | "eligible" | "category" | "kind" | "hintKey">
): boolean {
  if (typeof obs.criticalProtected === "boolean") {
    return obs.criticalProtected;
  }
  if (obs.eligible) return false;
  if (obs.kind === "mount" || obs.hintKey === "hint.orbstack_mount") return false;
  return (
    obs.category === "virtual_disk" ||
    obs.category === "system" ||
    obs.category === "repository_metadata" ||
    obs.category === "backups"
  );
}

function resolveNoticeKeyAndSeverity(
  obs: Pick<
    Observation,
    "noticeKey" | "noticeSeverity" | "criticalProtected" | "eligible" | "category" | "kind" | "hintKey"
  >
): { key: string; severity: ObservationNotice["severity"] } | null {
  if (obs.noticeKey) {
    return {
      key: obs.noticeKey,
      severity: obs.noticeSeverity ?? (obs.criticalProtected ? "danger" : "info")
    };
  }
  if (obs.hintKey && Object.hasOwn(HINT_TO_NOTICE, obs.hintKey)) {
    return HINT_TO_NOTICE[obs.hintKey];
  }
  if (isCriticalProtected(obs)) {
    if (obs.category === "virtual_disk") return { key: "warn.vm", severity: "danger" };
    if (obs.category === "system") return { key: "warn.system", severity: "danger" };
    if (obs.category === "repository_metadata") return { key: "warn.git", severity: "danger" };
    if (obs.category === "backups") return { key: "warn.backups", severity: "danger" };
  }
  if (obs.category === "simulators") {
    return { key: "warn.xcode_simulators", severity: "info" };
  }
  return null;
}

export function resolveObservationNotice(
  obs: Pick<
    Observation,
    "noticeKey" | "noticeSeverity" | "criticalProtected" | "eligible" | "category" | "kind" | "hintKey"
  >,
  locale: Locale = "pt-BR"
): ObservationNotice | null {
  const resolved = resolveNoticeKeyAndSeverity(obs);
  if (!resolved) return null;

  const titleKey = `${resolved.key}.title`;
  const reasonKey = `${resolved.key}.reason`;
  if (!Object.hasOwn(catalogs["en-US"], titleKey) || !Object.hasOwn(catalogs["en-US"], reasonKey)) {
    return null;
  }

  const safeKey = `${resolved.key}.safe`;
  const safeAlternative = Object.hasOwn(catalogs["en-US"], safeKey)
    ? translate(locale, safeKey as MessageKey)
    : undefined;

  return {
    severity: resolved.severity,
    title: translate(locale, titleKey as MessageKey),
    reason: translate(locale, reasonKey as MessageKey),
    ...(safeAlternative ? { safeAlternative } : {})
  };
}

export function getGuidedCommands(
  obs: Pick<Observation, "guidedCommand" | "guidedCommands">
): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  const list =
    Array.isArray(obs.guidedCommands) && obs.guidedCommands.length > 0
      ? obs.guidedCommands
      : obs.guidedCommand
        ? [obs.guidedCommand]
        : [];
  for (const raw of list) {
    const cmd = raw.trim();
    if (cmd && !seen.has(cmd)) {
      seen.add(cmd);
      out.push(cmd);
    }
  }
  return out;
}
