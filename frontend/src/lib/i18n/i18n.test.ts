import { describe, expect, it } from "vitest";
import { catalogs, extractPlaceholders, resolveLocale, translate, type MessageKey } from "./index";

describe("i18n locale resolution and translation", () => {
  it("resolves explicit preferences and auto-detects pt vs en-US fallback", () => {
    expect(resolveLocale("pt-BR", "en-US")).toBe("pt-BR");
    expect(resolveLocale("en-US", "pt-BR")).toBe("en-US");
    expect(resolveLocale("auto", "pt-BR")).toBe("pt-BR");
    expect(resolveLocale("auto", "pt-PT")).toBe("pt-BR");
    expect(resolveLocale("auto", "en-US")).toBe("en-US");
    expect(resolveLocale("auto", "es-ES")).toBe("en-US");
    expect(resolveLocale(undefined, "fr-FR")).toBe("en-US");
  });

  it("interpolates placeholders across en-US and pt-BR", () => {
    expect(translate("en-US", "hub.titleMeasuring", { completed: 3, total: 8 })).toBe(
      "Scanning storage areas (3/8)"
    );
    expect(translate("pt-BR", "hub.titleMeasuring", { completed: 3, total: 8 })).toBe(
      "Verificando áreas de armazenamento (3/8)"
    );
  });

  it("maintains strict key, non-empty, and placeholder parity between en-US and pt-BR", () => {
    const enKeys = Object.keys(catalogs["en-US"]).sort() as MessageKey[];
    const ptKeys = Object.keys(catalogs["pt-BR"]).sort() as MessageKey[];
    expect(ptKeys).toEqual(enKeys);

    for (const key of enKeys) {
      const enVal = catalogs["en-US"][key];
      const ptVal = catalogs["pt-BR"][key];
      expect(enVal.trim().length, `empty en-US value for ${key}`).toBeGreaterThan(0);
      expect(ptVal.trim().length, `empty pt-BR value for ${key}`).toBeGreaterThan(0);
      expect(
        extractPlaceholders(ptVal),
        `placeholder mismatch for ${key}`
      ).toEqual(extractPlaceholders(enVal));
    }
  });
});
