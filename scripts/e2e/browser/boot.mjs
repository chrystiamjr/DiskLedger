import { installWailsShim } from "./wails-shim.mjs";
import { SCENARIOS, runScreenshotMode } from "./scenarios.mjs";

const cfg = window.__E2E_CONFIG__ || { fixture: {}, mode: "overview" };
const ctx = installWailsShim(cfg);

window.addEventListener("load", () => {
  document.documentElement.setAttribute("data-theme", "dark");
  const runner = SCENARIOS[cfg.mode];
  if (runner) {
    void runner(ctx);
  } else {
    void runScreenshotMode(cfg.mode);
  }
});
