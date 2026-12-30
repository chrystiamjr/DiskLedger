import { catalogs, translate, type MessageKey } from "./i18n";
import type { Locale, Observation } from "./types";

export interface ObservationNotice {
  severity: "info" | "warn" | "danger";
  title: string;
  reason: string;
  safeAlternative?: string;
}

export function isVirtualDiskItem(obs: Pick<Observation, "isVirtualDisk">): boolean {
  return obs.isVirtualDisk === true;
}

export function isCriticalProtected(obs: Pick<Observation, "criticalProtected">): boolean {
  return obs.criticalProtected === true;
}

export function resolveObservationNotice(
  obs: Pick<Observation, "noticeKey" | "noticeSeverity" | "criticalProtected">,
  locale: Locale = "pt-BR"
): ObservationNotice | null {
  if (!obs.noticeKey) return null;

  const titleKey = `${obs.noticeKey}.title`;
  const reasonKey = `${obs.noticeKey}.reason`;
  if (!Object.hasOwn(catalogs["en-US"], titleKey) || !Object.hasOwn(catalogs["en-US"], reasonKey)) {
    return null;
  }

  const safeKey = `${obs.noticeKey}.safe`;
  const safeAlternative = Object.hasOwn(catalogs["en-US"], safeKey)
    ? translate(locale, safeKey as MessageKey)
    : undefined;

  return {
    severity: obs.noticeSeverity ?? (obs.criticalProtected ? "danger" : "info"),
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
