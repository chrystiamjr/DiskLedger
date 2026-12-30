import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

test("E2E Wails shim covers every method exported in frontend/wailsjs/go/bridge/App.d.ts", () => {
  const dts = readFileSync(
    new URL("../../frontend/wailsjs/go/bridge/App.d.ts", import.meta.url),
    "utf8"
  );
  const shim = readFileSync(new URL("./browser/wails-shim.mjs", import.meta.url), "utf8");

  const exportedMethods = Array.from(dts.matchAll(/export function ([A-Za-z0-9_]+)\(/g)).map(
    (m) => m[1]
  );
  assert.ok(exportedMethods.length >= 15, `expected >= 15 Wails methods, got ${exportedMethods.length}`);

  for (const method of exportedMethods) {
    const pattern = new RegExp(`\\b${method}\\s*:`);
    assert.match(shim, pattern, `Wails shim missing bridge method "${method}"`);
  }
});
