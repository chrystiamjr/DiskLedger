import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { checkTranslations } from "./check-translations.mjs";

test("live DiskLedger translation catalogs and Go HintKeys have strict parity", () => {
  const res = checkTranslations({
    enSource: readFileSync(new URL("../frontend/src/lib/i18n/en-US.ts", import.meta.url), "utf8"),
    ptSource: readFileSync(new URL("../frontend/src/lib/i18n/pt-BR.ts", import.meta.url), "utf8"),
    goClassifySource: readFileSync(new URL("../internal/classify/classify.go", import.meta.url), "utf8"),
    goPolicySource: readFileSync(new URL("../internal/policy/policy.go", import.meta.url), "utf8")
  });
  assert.equal(res.ok, true, res.errors.join("\n"));
  assert.equal(res.enCount, res.ptCount);
  assert.ok(res.goHintKeys >= 15);
  assert.ok(res.goNoticeKeys >= 15);
});

test("checkTranslations detects missing keys, placeholder drift, and unmapped Go HintKeys", () => {
  const res = checkTranslations({
    enSource: `"a.one": "Hello {name}", "hint.ok": "OK"`,
    ptSource: `"a.one": "Olá {user}", "extra.key": "Oops"`,
    goClassifySource: `return "x", "hint.missing_in_ui"`,
    goPolicySource: `d.NoticeKey = "warn.missing_notice"`
  });
  assert.equal(res.ok, false);
  assert.ok(res.errors.some((e) => e.includes("Placeholder mismatch")));
  assert.ok(res.errors.some((e) => e.includes("Extra pt-BR key")));
  assert.ok(res.errors.some((e) => e.includes("hint.missing_in_ui")));
  assert.ok(res.errors.some((e) => e.includes("warn.missing_notice.title")));
});
