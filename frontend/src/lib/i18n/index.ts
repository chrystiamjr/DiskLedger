import type { LanguagePreference, Locale } from "../types";
import { enUS, type MessageKey } from "./en-US";
import { ptBR } from "./pt-BR";

export type { MessageKey };

export const catalogs: Record<Locale, Record<MessageKey, string>> = {
  "en-US": enUS,
  "pt-BR": ptBR
};

export function resolveLocale(
  preference: LanguagePreference | string | null | undefined,
  navigatorLanguage: string = typeof navigator !== "undefined" ? navigator.language : "en-US"
): Locale {
  if (preference === "pt-BR") return "pt-BR";
  if (preference === "en-US") return "en-US";
  const normalized = String(navigatorLanguage ?? "").toLowerCase();
  if (normalized.startsWith("pt")) {
    return "pt-BR";
  }
  return "en-US";
}

export function translate(
  locale: Locale,
  key: MessageKey,
  params?: Record<string, string | number>
): string {
  const dict = catalogs[locale] ?? enUS;
  let text = dict[key] ?? enUS[key] ?? key;
  if (params) {
    for (const [paramKey, value] of Object.entries(params)) {
      text = text.replaceAll(`{${paramKey}}`, String(value));
    }
  }
  return text;
}

export function extractPlaceholders(template: string): string[] {
  const matches = template.match(/\{[a-zA-Z0-9_]+\}/g) ?? [];
  return Array.from(new Set(matches)).sort();
}
