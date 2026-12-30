#!/usr/bin/env node
import { execFileSync, spawn } from "node:child_process";
import {
  existsSync,
  mkdirSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync
} from "node:fs";
import http from "node:http";
import { extname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { acceptanceStatus, readContract } from "./contract.mjs";

const MIME = {
  ".html": "text/html; charset=utf-8",
  ".js": "application/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".json": "application/json; charset=utf-8"
};

function findChromeBinary() {
  const candidates = [
    process.env.CHROME_BIN,
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
    "/Applications/Chromium.app/Contents/MacOS/Chromium",
    "/usr/bin/google-chrome",
    "/usr/bin/chromium"
  ].filter(Boolean);
  for (const c of candidates) {
    if (existsSync(c)) return c;
  }
  return null;
}

function buildShimScript(fixture, mode) {
  const safeFixture = JSON.stringify(fixture).replace(/</g, "\\u003c");
  const safeMode = JSON.stringify(mode);
  return `<script>
(function () {
  const fixture = ${safeFixture};
  const mode = ${safeMode};
  const listeners = new Map();
  const copiedCommands = [];
  function emit(name, payload) {
    const fns = listeners.get(name) || [];
    for (const fn of fns) fn(payload);
  }
  window.runtime = {
    EventsOnMultiple(name, cb) {
      if (!listeners.has(name)) listeners.set(name, new Set());
      listeners.get(name).add(cb);
      return () => listeners.get(name)?.delete(cb);
    },
    EventsOn(name, cb) {
      return window.runtime.EventsOnMultiple(name, cb);
    },
    EventsOff(name) {
      listeners.delete(name);
    },
    ClipboardSetText: async (text) => {
      copiedCommands.push(String(text));
      return true;
    }
  };
  const settings = {
    language:
      mode === "ai-verify" ||
      mode === "ai-hf" ||
      mode === "ai-ollama" ||
      mode === "runtime-verify" ||
      mode === "pkg-verify"
        ? "pt-BR"
        : "auto",
    presets: { docker: true, simulators: true, aiModels: true, packageStores: true, agentWorktrees: true, applications: true, buildCaches: true, userCaches: true, personalFolders: true, hprofDumps: true },
    customRoots: [],
    dumpScanFolders: [fixture.homeDir || "/Users/test"],
    excludedPatterns: ["node_modules", ".git"],
    budgetSeconds: 30,
    areaTimeoutSeconds: 15,
    overviewDepth: 0,
    maxChildren: 200,
    minDisplayMiB: 0,
    largeFileMiB: 100,
    includeLargeFilesByDefault: false,
    dumpMinSizeMB: 0,
    dumpMinAgeDays: 0,
    appDetection: true
  };
  const scanObservations =
    mode === "ai-verify" || mode === "ai-hf" || mode === "ai-ollama"
      ? fixture.aiObservations || []
      : mode === "runtime-verify"
        ? fixture.runtimeObservations || []
        : mode === "pkg-verify"
          ? fixture.pkgObservations || []
          : fixture.observations || [];
  window.go = {
    bridge: {
      App: {
        GetVolumeInfo: async () => ({ path: fixture.homeDir || "/Users/test", totalBytes: 500 * 1024 ** 3, usedBytes: 420 * 1024 ** 3, availableBytes: 80 * 1024 ** 3 }),
        GetSettings: async () => settings,
        SaveSettings: async (s) => s,
        ResetSettings: async () => settings,
        ListQuarantine: async () => fixture.quarantine || [],
        ListScanHistory: async () => fixture.history || [],
        CompareScans: async () => ({
          before: {},
          after: {},
          volumeAvailableDelta: 0,
          volumeUsedDelta: 0,
          measuredDelta: 0,
          quarantineBytesDelta: 0,
          quarantineCountDelta: 0,
          grewCount: 0,
          shrankCount: 0,
          addedCount: 0,
          removedCount: 0,
          unchangedCount: 0,
          unmeasuredCount: 0,
          items: []
        }),
        ListLocalSnapshots: async () => fixture.snapshots || { available: true, snapshots: [], guidedThinCommand: "tmutil thinlocalsnapshots / 10000000000 1", checkedAtUnix: Math.floor(Date.now() / 1000) },
        StartFullScan: async () => {
          setTimeout(() => {
            for (const obs of scanObservations) emit("scan:observation", obs);
            emit("scan:progress", { completed: 1, total: 1, currentPath: "", elapsedMs: 120, phase: "done", percent: 100 });
            emit("scan:done", { scanId: "e2e-1", mode: "full", count: scanObservations.length, cancelled: false, elapsedMs: 120 });
          }, 40);
        },
        InspectRoot: async (root) => {
          const drillObs = root === fixture.hfDrillPath ? fixture.hfDrillObservations || [] : [];
          setTimeout(() => {
            for (const obs of drillObs) emit("scan:observation", obs);
            emit("scan:done", { scanId: "e2e-drill", mode: "inspect", root, count: drillObs.length, cancelled: false, elapsedMs: 25 });
          }, 30);
        },
        RetryArea: async () => {},
        ScanDumps: async () => {},
        CancelScan: async () => {},
        SelectDirectory: async () => "",
        StageToQuarantine: async () => [],
        RestoreFromQuarantine: async () => ({}),
        PurgeQuarantine: async () => [],
        RevealInFinder: async () => {},
        ExportDiagnosticReport: async (req) => ({ saved: true, cancelled: false, path: "/Users/test/Desktop/diskledger-report.md", displayPath: "~/Desktop/diskledger-report.md", format: req?.format || "markdown", bytesWritten: 512 })
      }
    }
  };
  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  async function runAiVerification() {
    const errors = [];
    const checks = {};
    const assert = (name, cond, detail) => {
      checks[name] = Boolean(cond);
      if (!cond) errors.push(name + (detail ? ": " + detail : ""));
    };
    try {
      await sleep(120);
      // 1. Settings tab: aiModels preset checkbox checked by default.
      const tabs = Array.from(document.querySelectorAll('[role="tab"]'));
      const settingsTab = tabs.find((el) => (el.textContent || "").includes("Configurações"));
      assert("settings_tab_found", Boolean(settingsTab));
      if (settingsTab) {
        settingsTab.click();
        await sleep(120);
      }
      const aiLabel = Array.from(document.querySelectorAll(".settings-form label.row-item")).find((el) =>
        (el.textContent || "").includes("Modelos e caches de IA")
      );
      const aiCheckbox = aiLabel?.querySelector('input[type="checkbox"]');
      assert("settings_ai_preset_checked", Boolean(aiCheckbox && aiCheckbox.checked));

      // 2. Overview tab + Start Scan -> AI rows strictly Guided, zero quarantine checkboxes.
      const overviewTab = tabs.find((el) => (el.textContent || "").includes("Visão Geral"));
      if (overviewTab) overviewTab.click();
      await sleep(120);
      const startBtn = document.querySelector(".ring-center-btn");
      assert("start_scan_button_found", Boolean(startBtn));
      if (startBtn) startBtn.click();
      await sleep(260);

      const rows = Array.from(document.querySelectorAll(".row"));
      assert("overview_ai_rows_rendered", rows.length >= 5, "rows=" + rows.length);
      const allNoCheckbox = rows.every((r) => !r.querySelector('input[type="checkbox"]'));
      assert("overview_ai_all_no_quarantine_checkbox", allNoCheckbox);

      // 3. Select Hugging Face Hub -> guided mode + danger warning + copy both hf commands + drill-down blocked.
      const hfRow = rows.find((r) => (r.textContent || "").includes("huggingface"));
      assert("hf_row_found", Boolean(hfRow));
      if (hfRow) {
        hfRow.click();
        await sleep(120);
        const inspText = document.querySelector(".inspector")?.textContent || "";
        const hasDangerCallout = Boolean(document.querySelector(".inspector .callout.danger"));
        assert(
          "hf_danger_callout_and_guided_mode",
          hasDangerCallout &&
            inspText.includes("Guiado") &&
            inspText.includes("Hugging Face Hub") &&
            inspText.includes("blobs")
        );
        const hfCopyBtns = Array.from(document.querySelectorAll(".inspector .btn-cmd-copy"));
        assert("hf_copy_buttons_count", hfCopyBtns.length === 2, "count=" + hfCopyBtns.length);
        for (const btn of hfCopyBtns) btn.click();
        await sleep(80);
        assert("hf_copied_ls_and_dry_run", copiedCommands.includes("hf cache ls") && copiedCommands.includes("hf cache rm --dry-run"), JSON.stringify(copiedCommands));

        // Drill-down inside HF Hub -> nested model must also have zero quarantine checkboxes and guided mode.
        const openBtn = hfRow.querySelector("button");
        assert("hf_open_drill_button_found", Boolean(openBtn));
        if (openBtn) {
          openBtn.click();
          await sleep(180);
          const drillRows = Array.from(document.querySelectorAll(".row"));
          assert("hf_drill_rows_rendered", drillRows.length >= 1, "drillRows=" + drillRows.length);
          drillRows[0]?.click();
          await sleep(100);
          const drillInspText = document.querySelector(".inspector")?.textContent || "";
          const drillNoCheckbox = drillRows.every((r) => !r.querySelector('input[type="checkbox"]'));
          assert(
            "hf_drill_no_partial_quarantine",
            drillNoCheckbox &&
              drillInspText.includes("Guiado") &&
              !drillInspText.includes("Mover para Quarentena")
          );
        }
      }

      // 4. Back to Overview -> select Ollama override -> launchctl setenv warn + copyable commands.
      const overviewCrumb = Array.from(document.querySelectorAll(".crumb-link")).find((el) =>
        (el.textContent || "").includes("Visão Geral")
      );
      if (overviewCrumb) {
        overviewCrumb.click();
        await sleep(150);
      }
      const rowsAfterBack = Array.from(document.querySelectorAll(".row"));
      const ollamaRow = rowsAfterBack.find((r) => (r.textContent || "").includes("ollama-gui-override"));
      assert("ollama_override_row_found", Boolean(ollamaRow));
      if (ollamaRow) {
        ollamaRow.click();
        await sleep(120);
        const inspText = document.querySelector(".inspector")?.textContent || "";
        const hasWarnCallout = Boolean(document.querySelector(".inspector .callout.warn"));
        assert("ollama_launchctl_warn_visible", hasWarnCallout && inspText.includes("launchctl setenv OLLAMA_MODELS"));
        const ollamaCopyBtns = Array.from(document.querySelectorAll(".inspector .btn-cmd-copy"));
        assert("ollama_copy_buttons_count", ollamaCopyBtns.length === 3, "count=" + ollamaCopyBtns.length);
        for (const btn of ollamaCopyBtns) btn.click();
        await sleep(80);
        assert(
          "ollama_copied_commands",
          copiedCommands.includes("ollama list") &&
            copiedCommands.includes("ollama rm <model>") &&
            copiedCommands.includes("launchctl getenv OLLAMA_MODELS"),
          JSON.stringify(copiedCommands)
        );
      }
    } catch (err) {
      errors.push(String(err));
    }
    await fetch("/__e2e_result", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ ok: errors.length === 0, checks, copiedCommands, errors })
    });
  }

  async function runRuntimeVerification() {
    const errors = [];
    const checks = {};
    const assert = (name, cond, detail) => {
      checks[name] = Boolean(cond);
      if (!cond) errors.push(name + (detail ? ": " + detail : ""));
    };
    try {
      await sleep(120);
      const startBtn = document.querySelector(".ring-center-btn");
      assert("runtime_start_btn_found", Boolean(startBtn));
      if (startBtn) startBtn.click();
      await sleep(260);

      const rows = Array.from(document.querySelectorAll(".row"));
      assert("runtime_rows_rendered", rows.length >= 5, "rows=" + rows.length);
      assert(
        "runtime_zero_quarantine_checkboxes",
        rows.every((r) => !r.querySelector('input[type="checkbox"]'))
      );

      // 1. OrbStack sparse VM disk -> Limite lógico vs Blocos alocados + ~8 TB warning + copy-only commands.
      const orbRow = rows.find((r) => (r.textContent || "").includes("HUAQ24HBR6.dev.orbstack"));
      assert("orbstack_disk_row_found", Boolean(orbRow));
      if (orbRow) {
        orbRow.click();
        await sleep(120);
        const text = document.querySelector(".inspector")?.textContent || "";
        assert(
          "orbstack_logical_vs_allocated_and_8tb",
          text.includes("Blocos alocados") &&
            text.includes("Limite lógico") &&
            text.includes("8 TB") &&
            !text.includes("Mover para Quarentena")
        );
        const copyBtns = Array.from(document.querySelectorAll(".inspector .btn-cmd-copy"));
        for (const btn of copyBtns) btn.click();
        await sleep(60);
        assert(
          "orbstack_copy_cmds_safe",
          copiedCommands.includes("docker system df") &&
            copiedCommands.includes("orb status") &&
            copiedCommands.every((c) => !c.includes("--privileged"))
        );
      }

      // 2. ~/OrbStack 0-byte virtual mount -> 0 B + Somente leitura + mount notice.
      const orbMountRow = rows.find((r) => (r.textContent || "").includes("~/OrbStack"));
      assert("orbstack_mount_row_found", Boolean(orbMountRow));
      if (orbMountRow) {
        orbMountRow.click();
        await sleep(120);
        const text = document.querySelector(".inspector")?.textContent || "";
        assert(
          "orbstack_mount_zero_bytes_readonly",
          text.includes("0 B") &&
            text.includes("Somente leitura") &&
            text.includes("Mount virtual") &&
            !text.includes("Mover para Quarentena")
        );
      }

      // 3. Colima diffdisk -> Limite lógico vs Blocos alocados + diffdisk warning.
      const colimaRow = rows.find((r) => (r.textContent || "").includes(".colima"));
      assert("colima_row_found", Boolean(colimaRow));
      if (colimaRow) {
        colimaRow.click();
        await sleep(120);
        const text = document.querySelector(".inspector")?.textContent || "";
        assert("colima_diffdisk_warning", text.includes("diffdisk") && text.includes("colima status"));
      }

      // 4. Xcode DerivedData + CoreSimulator -> copy-only commands (including simctl delete unavailable).
      const derivedRow = rows.find((r) => (r.textContent || "").includes("DerivedData"));
      assert("xcode_derived_row_found", Boolean(derivedRow));
      if (derivedRow) {
        derivedRow.click();
        await sleep(120);
        const text = document.querySelector(".inspector")?.textContent || "";
        assert(
          "xcode_derived_guided_readonly",
          text.includes("DerivedData") &&
            text.includes("Guiado") &&
            !text.includes("Mover para Quarentena")
        );
      }

      const simRow = rows.find((r) => (r.textContent || "").includes("CoreSimulator"));
      assert("xcode_sim_row_found", Boolean(simRow));
      if (simRow) {
        simRow.click();
        await sleep(120);
        const copyBtns = Array.from(document.querySelectorAll(".inspector .btn-cmd-copy"));
        for (const btn of copyBtns) btn.click();
        await sleep(60);
        assert(
          "xcode_simctl_delete_unavailable_copyable",
          copiedCommands.includes("xcrun simctl delete unavailable"),
          JSON.stringify(copiedCommands)
        );
      }
    } catch (err) {
      errors.push(String(err));
    }
    await fetch("/__e2e_result", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ ok: errors.length === 0, checks, copiedCommands, errors })
    });
  }

  async function runPkgWorktreeVerification() {
    const errors = [];
    const checks = {};
    const assert = (name, cond, detail) => {
      checks[name] = Boolean(cond);
      if (!cond) errors.push(name + (detail ? ": " + detail : ""));
    };
    try {
      await sleep(120);
      const startBtn = document.querySelector(".ring-center-btn");
      assert("pkg_start_btn_found", Boolean(startBtn));
      if (startBtn) startBtn.click();
      await sleep(260);

      const allRows = Array.from(document.querySelectorAll(".row"));
      assert("pkg_rows_rendered", allRows.length >= 6, "rows=" + allRows.length);
      assert(
        "pkg_zero_quarantine_checkboxes",
        allRows.every((r) => !r.querySelector('input[type="checkbox"]'))
      );

      // 1. Age filter (>= 30d) filters out recent items and retains 45d-old Bun & worktrees.
      const ageSelect = document.querySelector(".age-select");
      assert("age_filter_select_found", Boolean(ageSelect));
      if (ageSelect) {
        ageSelect.value = "30";
        ageSelect.dispatchEvent(new Event("change", { bubbles: true }));
        await sleep(120);
      }
      const agedRows = Array.from(document.querySelectorAll(".row"));
      assert("age_filter_30d_reduced_rows", agedRows.length >= 3 && agedRows.length < allRows.length, "aged=" + agedRows.length + " all=" + allRows.length);

      // 2. Bun cache -> danger warning about <cache>/links/ and copyable dry-run (never bun pm cache rm).
      const bunRow = agedRows.find((r) => (r.textContent || "").includes(".bun/install/cache"));
      assert("bun_row_found", Boolean(bunRow));
      if (bunRow) {
        bunRow.click();
        await sleep(120);
        const text = document.querySelector(".inspector")?.textContent || "";
        const hasDanger = Boolean(document.querySelector(".inspector .callout.danger"));
        assert("bun_links_danger_warning", hasDanger && text.includes("<cache>/links/") && text.includes("bun pm cache prune --dry-run"));
        const copyBtns = Array.from(document.querySelectorAll(".inspector .btn-cmd-copy"));
        for (const btn of copyBtns) btn.click();
        await sleep(60);
        assert(
          "bun_copy_cmds_safe",
          copiedCommands.includes("bun pm cache prune --dry-run") &&
            copiedCommands.every((c) => !c.includes("bun pm cache rm")),
          JSON.stringify(copiedCommands)
        );
      }

      // 3. Dirty git worktree -> danger warning, Somente leitura, ZERO copy/remove buttons.
      const dirtyRow = agedRows.find((r) => (r.textContent || "").includes("wt-dirty"));
      assert("dirty_wt_row_found", Boolean(dirtyRow));
      if (dirtyRow) {
        dirtyRow.click();
        await sleep(120);
        const text = document.querySelector(".inspector")?.textContent || "";
        const copyBtns = document.querySelectorAll(".inspector .btn-cmd-copy");
        assert(
          "dirty_wt_strictly_readonly_no_commands",
          Boolean(document.querySelector(".inspector .callout.danger")) &&
            text.includes("Somente leitura") &&
            copyBtns.length === 0 &&
            !text.includes("git worktree remove")
        );
      }

      // 4. Clean git worktree -> Guiado + copyable git worktree remove.
      const cleanRow = agedRows.find((r) => (r.textContent || "").includes("repo-clean"));
      assert("clean_wt_row_found", Boolean(cleanRow));
      if (cleanRow) {
        cleanRow.click();
        await sleep(120);
        const copyBtns = Array.from(document.querySelectorAll(".inspector .btn-cmd-copy"));
        for (const btn of copyBtns) btn.click();
        await sleep(60);
        assert(
          "clean_wt_copy_remove_cmd",
          copiedCommands.some((c) => c.startsWith("git worktree remove ")),
          JSON.stringify(copiedCommands)
        );
      }
    } catch (err) {
      errors.push(String(err));
    }
    await fetch("/__e2e_result", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ ok: errors.length === 0, checks, copiedCommands, errors })
    });
  }

  window.addEventListener("load", () => {
    document.documentElement.setAttribute("data-theme", "dark");
    if (mode === "ai-verify") {
      runAiVerification();
      return;
    }
    if (mode === "runtime-verify") {
      runRuntimeVerification();
      return;
    }
    if (mode === "pkg-verify") {
      runPkgWorktreeVerification();
      return;
    }
    setTimeout(() => {
      const startBtn = document.querySelector(".ring-center-btn");
      if (startBtn) startBtn.click();
      setTimeout(() => {
        if (mode === "critical") {
          const rows = Array.from(document.querySelectorAll(".row"));
          const dockerRow = rows.find((r) => (r.textContent || "").includes("Docker"));
          if (dockerRow) dockerRow.click();
        } else if (mode === "ai-hf") {
          const rows = Array.from(document.querySelectorAll(".row"));
          const hfRow = rows.find((r) => (r.textContent || "").includes("huggingface"));
          if (hfRow) hfRow.click();
        } else if (mode === "ai-ollama") {
          const rows = Array.from(document.querySelectorAll(".row"));
          const ollamaRow = rows.find((r) => (r.textContent || "").includes("ollama-gui-override"));
          if (ollamaRow) ollamaRow.click();
        } else {
          const legendBtn = document.querySelector(".legend-btn");
          if (legendBtn) legendBtn.click();
        }
      }, 350);
    }, 150);
  });
})();
</script>`;
}

function startFixtureServer(distDir, scenarioFixtures) {
  return new Promise((resolveServer) => {
    let latestVerifyResult = null;
    const server = http.createServer((req, res) => {
      const url = new URL(req.url || "/", "http://127.0.0.1");
      if (req.method === "POST" && url.pathname === "/__e2e_result") {
        let body = "";
        req.on("data", (chunk) => {
          body += chunk.toString();
        });
        req.on("end", () => {
          try {
            latestVerifyResult = JSON.parse(body);
          } catch (err) {
            latestVerifyResult = { ok: false, errors: [String(err)] };
          }
          res.writeHead(200, { "Content-Type": MIME[".json"] });
          res.end('{"received":true}');
        });
        return;
      }
      if (url.pathname === "/" || url.pathname === "/index.html") {
        const scenario = url.searchParams.get("scenario") || "happy-path";
        const mode = url.searchParams.get("mode") || "overview";
        const fixture = scenarioFixtures[scenario] || { homeDir: "/Users/test", observations: [], quarantine: [] };
        const html = readFileSync(join(distDir, "index.html"), "utf8").replace(
          "<head>",
          `<head>${buildShimScript(fixture, mode)}`
        );
        res.writeHead(200, { "Content-Type": MIME[".html"] });
        res.end(html);
        return;
      }
      const filePath = join(distDir, url.pathname.replace(/^\/+/, ""));
      if (!existsSync(filePath)) {
        res.writeHead(404);
        res.end("not found");
        return;
      }
      res.writeHead(200, { "Content-Type": MIME[extname(filePath)] || "application/octet-stream" });
      res.end(readFileSync(filePath));
    });
    server.listen(0, "127.0.0.1", () => {
      const addr = server.address();
      resolveServer({
        server,
        port: addr.port,
        getVerifyResult: () => latestVerifyResult
      });
    });
  });
}

function captureScreenshot(chromeBin, url, outPath, tmpProfile) {
  return new Promise((resolveCapture, rejectCapture) => {
    const child = spawn(
      chromeBin,
      [
        "--headless=new",
        "--disable-gpu",
        "--no-sandbox",
        "--hide-scrollbars",
        `--user-data-dir=${tmpProfile}`,
        "--window-size=1280,820",
        "--virtual-time-budget=2500",
        `--screenshot=${outPath}`,
        url
      ],
      { stdio: ["ignore", "pipe", "pipe"] }
    );
    let stderr = "";
    child.stderr.on("data", (chunk) => {
      stderr += chunk.toString();
    });
    const timer = setTimeout(() => {
      child.kill("SIGKILL");
      rejectCapture(new Error(`Headless screenshot timed out for ${url}`));
    }, 25000);
    child.on("error", (err) => {
      clearTimeout(timer);
      rejectCapture(err);
    });
    child.on("exit", (code) => {
      clearTimeout(timer);
      if (code !== 0 || !existsSync(outPath)) {
        rejectCapture(new Error(`Headless screenshot failed (${code}): ${stderr}`));
      } else {
        resolveCapture();
      }
    });
  });
}

function walkRelativeFiles(baseDir, currentDir = baseDir) {
  const out = [];
  for (const entry of readdirSync(currentDir, { withFileTypes: true })) {
    const full = join(currentDir, entry.name);
    if (entry.isDirectory()) {
      out.push(...walkRelativeFiles(baseDir, full));
    } else {
      out.push(relative(baseDir, full).replace(/\\/g, "/"));
    }
  }
  return out.sort();
}

function renderOfflineIndexHtml(report, contract) {
  const cards = contract.scenarios
    .map((s) => {
      const res = report.cases.find((c) => c.id === s.id);
      return `<section class="card">
        <h2>${s.id} — <span>${res?.status ?? "pending"}</span> (observed: <code>${res?.observed ?? "n/a"}</code>)</h2>
        <p><strong>Criterion:</strong> ${s.criterion}</p>
        <p><strong>Expected:</strong> ${s.expected}</p>
        <div class="shots">
          <figure><img src="scenarios/${s.id}/ui-overview.png" alt="${s.id} overview" /><figcaption>Overview + ? Cores</figcaption></figure>
          <figure><img src="scenarios/${s.id}/ui-critical.png" alt="${s.id} critical" /><figcaption>Critical Warning Inspector</figcaption></figure>
        </div>
      </section>`;
    })
    .join("\n");

  return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<title>DiskLedger E2E Acceptance Evidence (${report.ticket})</title>
<style>
  body { font-family: -apple-system, BlinkMacSystemFont, sans-serif; margin: 24px; background: #141416; color: #f5f5f7; }
  h1, h2 { margin-top: 0; }
  .meta { color: #a1a1a6; font-family: ui-monospace, monospace; font-size: 13px; margin-bottom: 20px; }
  .card { background: #1f1f22; border: 1px solid #38383a; border-radius: 10px; padding: 16px; margin-bottom: 18px; }
  .shots { display: grid; grid-template-columns: 1fr 1fr; gap: 14px; margin-top: 12px; }
  figure { margin: 0; }
  img { width: 100%; border-radius: 6px; border: 1px solid #38383a; }
  figcaption { font-size: 12px; color: #a1a1a6; margin-top: 6px; }
</style>
</head>
<body>
  <h1>DiskLedger E2E Acceptance — ${report.ticket} (${report.status})</h1>
  <div class="meta">Journey: ${report.journey} (Tier ${report.tier}) · Head: ${report.head_sha} · Run: ${report.ci_run_id}#${report.ci_run_attempt}</div>
  ${cards}
</body>
</html>\n`;
}

function parseArgs(argv) {
  const opts = { out: "/tmp/diskledger-e2e", allowDirty: false };
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === "--out") opts.out = argv[++i] ?? opts.out;
    else if (argv[i] === "--allow-dirty") opts.allowDirty = true;
  }
  return opts;
}

async function main() {
  const opts = parseArgs(process.argv.slice(2));
  const root = process.cwd();
  const outDir = resolve(opts.out);
  const evidenceDir = join(outDir, "evidence");
  rmSync(evidenceDir, { recursive: true, force: true });
  mkdirSync(evidenceDir, { recursive: true });

  const headSha = execFileSync("git", ["rev-parse", "HEAD"], { encoding: "utf8" }).trim();
  const dirty = execFileSync("git", ["status", "--porcelain"], { encoding: "utf8" }).trim().length > 0;
  if (dirty && !opts.allowDirty) {
    throw new Error("Refusing to generate acceptance evidence on a dirty working tree.");
  }

  // Build compiled Svelte bundle into an isolated temp directory so git working tree stays clean.
  const distDir = join(outDir, "frontend-dist");
  rmSync(distDir, { recursive: true, force: true });
  execFileSync("pnpm", ["exec", "vite", "build", "--outDir", distDir, "--emptyOutDir"], {
    cwd: join(root, "frontend"),
    stdio: "inherit"
  });

  // Run real Go E2E driver for happy-path and bad-path scenarios.
  execFileSync("go", ["run", "./cmd/e2e-driver", "--out", evidenceDir], {
    cwd: root,
    stdio: "inherit"
  });

  const driverSummary = JSON.parse(readFileSync(join(evidenceDir, "driver-summary.json"), "utf8"));
  const resolved = readContract();

  const chromeBin = findChromeBinary();
  if (!chromeBin) {
    throw new Error("Google Chrome / Chromium binary not found for UI screenshot capture.");
  }

  const scenarioFixtures = {};
  for (const s of resolved.contract.scenarios) {
    const obsPath = join(evidenceDir, "scenarios", s.id, "observations.json");
    scenarioFixtures[s.id] = JSON.parse(readFileSync(obsPath, "utf8"));
  }

  const { server, port, getVerifyResult } = await startFixtureServer(distDir, scenarioFixtures);
  const tmpProfile = join(outDir, ".chrome-profile");
  const aiEvidenceDir = join(outDir, "ai-radar-evidence");
  mkdirSync(tmpProfile, { recursive: true });
  mkdirSync(aiEvidenceDir, { recursive: true });
  let aiVerifyResult = null;
  let runtimeVerifyResult = null;
  let pkgVerifyResult = null;
  try {
    for (const s of resolved.contract.scenarios) {
      const scenDir = join(evidenceDir, "scenarios", s.id);
      await captureScreenshot(
        chromeBin,
        `http://127.0.0.1:${port}/?scenario=${encodeURIComponent(s.id)}&mode=overview`,
        join(scenDir, "ui-overview.png"),
        join(tmpProfile, `${s.id}-overview`)
      );
      await captureScreenshot(
        chromeBin,
        `http://127.0.0.1:${port}/?scenario=${encodeURIComponent(s.id)}&mode=critical`,
        join(scenDir, "ui-critical.png"),
        join(tmpProfile, `${s.id}-critical`)
      );
    }

    // Automated interactive UI verification for ENV-52 AI/LLM radar (zero Ollama install needed).
    await captureScreenshot(
      chromeBin,
      `http://127.0.0.1:${port}/?scenario=bad-path&mode=ai-verify`,
      join(aiEvidenceDir, "ui-ai-verify-final.png"),
      join(tmpProfile, "ai-verify")
    );
    aiVerifyResult = getVerifyResult();
    writeFileSync(
      join(aiEvidenceDir, "ai-verify-result.json"),
      JSON.stringify(aiVerifyResult, null, 2) + "\n"
    );
    if (!aiVerifyResult?.ok) {
      throw new Error(`AI/LLM radar UI verification failed: ${JSON.stringify(aiVerifyResult)}`);
    }

    // Automated interactive UI verification for ENV-53 Containers (Docker/OrbStack/Colima) & Xcode.
    await captureScreenshot(
      chromeBin,
      `http://127.0.0.1:${port}/?scenario=bad-path&mode=runtime-verify`,
      join(aiEvidenceDir, "ui-runtime-verify-final.png"),
      join(tmpProfile, "runtime-verify")
    );
    runtimeVerifyResult = getVerifyResult();
    writeFileSync(
      join(aiEvidenceDir, "runtime-verify-result.json"),
      JSON.stringify(runtimeVerifyResult, null, 2) + "\n"
    );
    if (!runtimeVerifyResult?.ok) {
      throw new Error(
        `Container/Xcode guided UI verification failed: ${JSON.stringify(runtimeVerifyResult)}`
      );
    }

    // Automated interactive UI verification for ENV-54 package stores, age filter, and clean/dirty worktrees.
    await captureScreenshot(
      chromeBin,
      `http://127.0.0.1:${port}/?scenario=bad-path&mode=pkg-verify`,
      join(aiEvidenceDir, "ui-pkg-verify-final.png"),
      join(tmpProfile, "pkg-verify")
    );
    pkgVerifyResult = getVerifyResult();
    writeFileSync(
      join(aiEvidenceDir, "pkg-verify-result.json"),
      JSON.stringify(pkgVerifyResult, null, 2) + "\n"
    );
    if (!pkgVerifyResult?.ok) {
      throw new Error(
        `Package stores/worktrees UI verification failed: ${JSON.stringify(pkgVerifyResult)}`
      );
    }

    await captureScreenshot(
      chromeBin,
      `http://127.0.0.1:${port}/?scenario=bad-path&mode=ai-hf`,
      join(aiEvidenceDir, "ui-ai-hf.png"),
      join(tmpProfile, "ai-hf")
    );
    await captureScreenshot(
      chromeBin,
      `http://127.0.0.1:${port}/?scenario=bad-path&mode=ai-ollama`,
      join(aiEvidenceDir, "ui-ai-ollama.png"),
      join(tmpProfile, "ai-ollama")
    );
  } finally {
    server.close();
    rmSync(tmpProfile, { recursive: true, force: true });
  }

  const ciRun = {
    id: process.env.GITHUB_RUN_ID || "local",
    run_attempt: process.env.GITHUB_RUN_ATTEMPT || "1"
  };

  const report = {
    schema_version: 1,
    ticket: resolved.contract.ticket,
    journey: resolved.contract.journey,
    tier: resolved.tier,
    head_sha: headSha,
    dirty,
    ci_run_id: String(ciRun.id),
    ci_run_attempt: String(ciRun.run_attempt),
    generated_at: new Date().toISOString(),
    status: driverSummary.status,
    cases: driverSummary.cases
  };

  writeFileSync(join(evidenceDir, "contract.json"), JSON.stringify(resolved.contract, null, 2) + "\n");
  writeFileSync(join(evidenceDir, "journeys.json"), JSON.stringify(resolved.catalog, null, 2) + "\n");
  writeFileSync(join(evidenceDir, "divergence.json"), JSON.stringify([], null, 2) + "\n");
  writeFileSync(join(evidenceDir, "report.json"), JSON.stringify(report, null, 2) + "\n");
  writeFileSync(join(evidenceDir, "index.html"), renderOfflineIndexHtml(report, resolved.contract));

  const files = walkRelativeFiles(evidenceDir);
  const verdict = acceptanceStatus(report, headSha, ciRun, files, resolved);
  console.log(
    JSON.stringify(
      {
        evidenceDir,
        verdict,
        filesCount: files.length,
        aiRadarUiChecks: aiVerifyResult?.checks ?? null,
        aiRadarCopiedCommands: aiVerifyResult?.copiedCommands ?? [],
        runtimeGuidedUiChecks: runtimeVerifyResult?.checks ?? null,
        runtimeGuidedCopiedCommands: runtimeVerifyResult?.copiedCommands ?? [],
        pkgWorktreeUiChecks: pkgVerifyResult?.checks ?? null,
        pkgWorktreeCopiedCommands: pkgVerifyResult?.copiedCommands ?? []
      },
      null,
      2
    )
  );
  if (verdict !== "passed" && !(dirty && opts.allowDirty)) {
    throw new Error(`Acceptance contract verdict is "${verdict}", expected "passed".`);
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().catch((err) => {
    console.error(err);
    process.exit(1);
  });
}
