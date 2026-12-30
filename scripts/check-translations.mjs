#!/usr/bin/env node
import { readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

export function parseCatalogKeys(tsSource) {
  const entries = new Map();
  const re = /"([a-zA-Z0-9._-]+)"\s*:\s*(?:\r?\n\s*)?"((?:[^"\\]|\\.)*)"/g;
  let m;
  while ((m = re.exec(tsSource)) !== null) {
    entries.set(m[1], m[2]);
  }
  return entries;
}

export function extractGoHintKeys(goSource) {
  const keys = new Set();
  const re = /"(hint\.[a-z0-9_]+)"/g;
  let m;
  while ((m = re.exec(goSource)) !== null) {
    keys.add(m[1]);
  }
  return Array.from(keys).sort();
}

export function extractGoNoticeKeys(goSource) {
  const keys = new Set();
  const re = /"(warn\.[a-z0-9_]+)"/g;
  let m;
  while ((m = re.exec(goSource)) !== null) {
    keys.add(m[1]);
  }
  return Array.from(keys).sort();
}

function placeholders(str) {
  return Array.from(new Set(str.match(/\{[a-zA-Z0-9_]+\}/g) ?? [])).sort();
}

export function checkTranslations({ enSource, ptSource, goClassifySource, goPolicySource = "" }) {
  const en = parseCatalogKeys(enSource);
  const pt = parseCatalogKeys(ptSource);
  const errors = [];

  if (en.size === 0) errors.push("en-US catalog parsed 0 keys");
  if (pt.size === 0) errors.push("pt-BR catalog parsed 0 keys");

  for (const [key, val] of en.entries()) {
    if (!pt.has(key)) {
      errors.push(`Missing pt-BR translation for key "${key}"`);
      continue;
    }
    const ptVal = pt.get(key);
    if (!val.trim()) errors.push(`Empty en-US value for "${key}"`);
    if (!ptVal.trim()) errors.push(`Empty pt-BR value for "${key}"`);
    const enPh = placeholders(val).join(",");
    const ptPh = placeholders(ptVal).join(",");
    if (enPh !== ptPh) {
      errors.push(`Placeholder mismatch on "${key}": en=[${enPh}] vs pt=[${ptPh}]`);
    }
  }

  for (const key of pt.keys()) {
    if (!en.has(key)) {
      errors.push(`Extra pt-BR key not present in en-US: "${key}"`);
    }
  }

  const goHintKeys = extractGoHintKeys(goClassifySource);
  for (const hintKey of goHintKeys) {
    if (!en.has(hintKey)) errors.push(`Go classify HintKey "${hintKey}" missing in en-US`);
    if (!pt.has(hintKey)) errors.push(`Go classify HintKey "${hintKey}" missing in pt-BR`);
  }

  const goNoticeKeys = extractGoNoticeKeys(goPolicySource);
  for (const noticeKey of goNoticeKeys) {
    for (const suffix of ["title", "reason"]) {
      const fullKey = `${noticeKey}.${suffix}`;
      if (!en.has(fullKey)) errors.push(`Go policy NoticeKey "${fullKey}" missing in en-US`);
      if (!pt.has(fullKey)) errors.push(`Go policy NoticeKey "${fullKey}" missing in pt-BR`);
    }
  }

  return {
    ok: errors.length === 0,
    enCount: en.size,
    ptCount: pt.size,
    goHintKeys: goHintKeys.length,
    goNoticeKeys: goNoticeKeys.length,
    errors
  };
}

function readGoDirSources(root, relDir) {
  const dir = resolve(root, relDir);
  const files = readdirSync(dir)
    .filter((f) => f.endsWith(".go") && !f.endsWith("_test.go"))
    .sort();
  return files.map((f) => readFileSync(resolve(dir, f), "utf8")).join("\n");
}

function main() {
  const root = process.cwd();
  const res = checkTranslations({
    enSource: readFileSync(resolve(root, "frontend/src/lib/i18n/en-US.ts"), "utf8"),
    ptSource: readFileSync(resolve(root, "frontend/src/lib/i18n/pt-BR.ts"), "utf8"),
    goClassifySource: readGoDirSources(root, "internal/classify"),
    goPolicySource: readGoDirSources(root, "internal/policy")
  });
  if (!res.ok) {
    console.error("Translation parity check failed:");
    for (const err of res.errors) console.error(`  - ${err}`);
    process.exit(1);
  }
  console.log(
    `Translation parity OK: ${res.enCount} en-US keys, ${res.ptCount} pt-BR keys, ${res.goHintKeys} Go HintKeys, ${res.goNoticeKeys} Go NoticeKeys.`
  );
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
