const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

export async function waitFor(predicate, timeoutMs = 1500, intervalMs = 20) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const value = predicate();
    if (value) return value;
    await sleep(intervalMs);
  }
  return predicate();
}

function createCollector() {
  const errors = [];
  const checks = {};
  const assert = (name, cond, detail) => {
    checks[name] = Boolean(cond);
    if (!cond) errors.push(name + (detail ? ": " + detail : ""));
  };
  return { errors, checks, assert };
}

async function reportResult(payload) {
  await fetch("/__e2e_result", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload)
  });
}

function findTab(label) {
  return Array.from(document.querySelectorAll('nav button[data-nav-tab], [role="tab"]')).find((el) =>
    (el.textContent || "").includes(label)
  );
}

async function clickCopyButtons() {
  const btns = Array.from(document.querySelectorAll(".inspector .btn-cmd-copy"));
  for (const btn of btns) btn.click();
  await sleep(40);
  return btns.length;
}

async function runAiVerification({ copiedCommands }) {
  const { errors, checks, assert } = createCollector();
  try {
    const settingsTab = await waitFor(() => findTab("Configurações"));
    assert("settings_tab_found", Boolean(settingsTab));
    if (settingsTab) settingsTab.click();

    const aiCheckbox = await waitFor(() => {
      const label = Array.from(document.querySelectorAll(".settings-form label.row-item")).find((el) =>
        (el.textContent || "").includes("Modelos e caches de IA")
      );
      return label?.querySelector('input[type="checkbox"]') ?? null;
    });
    assert("settings_ai_preset_checked", Boolean(aiCheckbox && aiCheckbox.checked));

    findTab("Visão Geral")?.click();
    const startBtn = await waitFor(() => document.querySelector(".ring-center-btn"));
    assert("start_scan_button_found", Boolean(startBtn));
    if (startBtn) startBtn.click();

    const rows = await waitFor(() => {
      const list = Array.from(document.querySelectorAll(".row"));
      return list.length >= 5 ? list : null;
    });
    assert("overview_ai_rows_rendered", Boolean(rows && rows.length >= 5), "rows=" + (rows?.length ?? 0));
    assert(
      "overview_ai_all_no_quarantine_checkbox",
      Boolean(rows && rows.every((r) => !r.querySelector('input[type="checkbox"]')))
    );

    const hfRow = rows?.find((r) => (r.textContent || "").includes("huggingface"));
    assert("hf_row_found", Boolean(hfRow));
    if (hfRow) {
      hfRow.click();
      await waitFor(() => (document.querySelector(".inspector")?.textContent || "").includes("Hugging Face Hub"));
      const inspText = document.querySelector(".inspector")?.textContent || "";
      assert(
        "hf_danger_callout_and_guided_mode",
        Boolean(document.querySelector(".inspector .callout.danger")) &&
          inspText.includes("Guiado") &&
          inspText.includes("Hugging Face Hub") &&
          inspText.includes("blobs")
      );
      const count = await clickCopyButtons();
      assert("hf_copy_buttons_count", count === 2, "count=" + count);
      assert(
        "hf_copied_ls_and_dry_run",
        copiedCommands.includes("hf cache ls") && copiedCommands.includes("hf cache rm --dry-run"),
        JSON.stringify(copiedCommands)
      );

      const openBtn = hfRow.querySelector("button");
      assert("hf_open_drill_button_found", Boolean(openBtn));
      if (openBtn) {
        openBtn.click();
        const drillRows = await waitFor(() => {
          const list = Array.from(document.querySelectorAll(".row"));
          return list.length >= 1 && list.length < rows.length ? list : null;
        });
        assert("hf_drill_rows_rendered", Boolean(drillRows && drillRows.length >= 1));
        drillRows?.[0]?.click();
        await sleep(50);
        const drillInspText = document.querySelector(".inspector")?.textContent || "";
        assert(
          "hf_drill_no_partial_quarantine",
          Boolean(drillRows && drillRows.every((r) => !r.querySelector('input[type="checkbox"]'))) &&
            drillInspText.includes("Guiado") &&
            !drillInspText.includes("Mover para Quarentena")
        );
      }
    }

    const overviewCrumb = Array.from(document.querySelectorAll(".crumb-link")).find((el) =>
      (el.textContent || "").includes("Visão Geral")
    );
    overviewCrumb?.click();
    const ollamaRow = await waitFor(() =>
      Array.from(document.querySelectorAll(".row")).find((r) =>
        (r.textContent || "").includes("ollama-gui-override")
      )
    );
    assert("ollama_override_row_found", Boolean(ollamaRow));
    if (ollamaRow) {
      ollamaRow.click();
      await waitFor(() =>
        (document.querySelector(".inspector")?.textContent || "").includes("launchctl setenv OLLAMA_MODELS")
      );
      const inspText = document.querySelector(".inspector")?.textContent || "";
      assert(
        "ollama_launchctl_warn_visible",
        Boolean(document.querySelector(".inspector .callout.warn")) &&
          inspText.includes("launchctl setenv OLLAMA_MODELS")
      );
      const count = await clickCopyButtons();
      assert("ollama_copy_buttons_count", count === 3, "count=" + count);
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
  await reportResult({ ok: errors.length === 0, checks, copiedCommands, errors });
}

async function runRuntimeVerification({ copiedCommands }) {
  const { errors, checks, assert } = createCollector();
  try {
    const startBtn = await waitFor(() => document.querySelector(".ring-center-btn"));
    assert("runtime_start_btn_found", Boolean(startBtn));
    if (startBtn) startBtn.click();

    const rows = await waitFor(() => {
      const list = Array.from(document.querySelectorAll(".row"));
      return list.length >= 5 ? list : null;
    });
    assert("runtime_rows_rendered", Boolean(rows && rows.length >= 5), "rows=" + (rows?.length ?? 0));
    assert(
      "runtime_zero_quarantine_checkboxes",
      Boolean(rows && rows.every((r) => !r.querySelector('input[type="checkbox"]')))
    );

    const orbRow = rows?.find((r) => (r.textContent || "").includes("HUAQ24HBR6.dev.orbstack"));
    assert("orbstack_disk_row_found", Boolean(orbRow));
    if (orbRow) {
      orbRow.click();
      await waitFor(() => (document.querySelector(".inspector")?.textContent || "").includes("8 TB"));
      const text = document.querySelector(".inspector")?.textContent || "";
      assert(
        "orbstack_logical_vs_allocated_and_8tb",
        text.includes("Blocos alocados") &&
          text.includes("Limite lógico") &&
          text.includes("8 TB") &&
          !text.includes("Mover para Quarentena")
      );
      await clickCopyButtons();
      assert(
        "orbstack_copy_cmds_safe",
        copiedCommands.includes("docker system df") &&
          copiedCommands.includes("orb status") &&
          copiedCommands.every((c) => !c.includes("--privileged"))
      );
    }

    const orbMountRow = rows?.find((r) => (r.textContent || "").includes("~/OrbStack"));
    assert("orbstack_mount_row_found", Boolean(orbMountRow));
    if (orbMountRow) {
      orbMountRow.click();
      await waitFor(() => (document.querySelector(".inspector")?.textContent || "").includes("Mount virtual"));
      const text = document.querySelector(".inspector")?.textContent || "";
      assert(
        "orbstack_mount_zero_bytes_readonly",
        text.includes("0 B") &&
          text.includes("Somente leitura") &&
          text.includes("Mount virtual") &&
          !text.includes("Mover para Quarentena")
      );
    }

    const colimaRow = rows?.find((r) => (r.textContent || "").includes(".colima"));
    assert("colima_row_found", Boolean(colimaRow));
    if (colimaRow) {
      colimaRow.click();
      await waitFor(() => (document.querySelector(".inspector")?.textContent || "").includes("colima status"));
      const text = document.querySelector(".inspector")?.textContent || "";
      assert("colima_diffdisk_warning", text.includes("diffdisk") && text.includes("colima status"));
    }

    const derivedRow = rows?.find((r) => (r.textContent || "").includes("DerivedData"));
    assert("xcode_derived_row_found", Boolean(derivedRow));
    if (derivedRow) {
      derivedRow.click();
      await waitFor(() => (document.querySelector(".inspector")?.textContent || "").includes("DerivedData"));
      const text = document.querySelector(".inspector")?.textContent || "";
      assert(
        "xcode_derived_guided_readonly",
        text.includes("DerivedData") &&
          text.includes("Guiado") &&
          !text.includes("Mover para Quarentena")
      );
    }

    const simRow = rows?.find((r) => (r.textContent || "").includes("CoreSimulator"));
    assert("xcode_sim_row_found", Boolean(simRow));
    if (simRow) {
      simRow.click();
      await waitFor(() => (document.querySelector(".inspector")?.textContent || "").includes("CoreSimulator"));
      await clickCopyButtons();
      assert(
        "xcode_simctl_delete_unavailable_copyable",
        copiedCommands.includes("xcrun simctl delete unavailable"),
        JSON.stringify(copiedCommands)
      );
    }
  } catch (err) {
    errors.push(String(err));
  }
  await reportResult({ ok: errors.length === 0, checks, copiedCommands, errors });
}

async function runPkgWorktreeVerification({ copiedCommands }) {
  const { errors, checks, assert } = createCollector();
  try {
    const startBtn = await waitFor(() => document.querySelector(".ring-center-btn"));
    assert("pkg_start_btn_found", Boolean(startBtn));
    if (startBtn) startBtn.click();

    const allRows = await waitFor(() => {
      const list = Array.from(document.querySelectorAll(".row"));
      return list.length >= 6 ? list : null;
    });
    assert("pkg_rows_rendered", Boolean(allRows && allRows.length >= 6), "rows=" + (allRows?.length ?? 0));
    assert(
      "pkg_zero_quarantine_checkboxes",
      Boolean(allRows && allRows.every((r) => !r.querySelector('input[type="checkbox"]')))
    );

    const ageSelect = document.querySelector(".age-select");
    assert("age_filter_select_found", Boolean(ageSelect));
    if (ageSelect) {
      ageSelect.value = "30";
      ageSelect.dispatchEvent(new Event("change", { bubbles: true }));
    }
    const agedRows = await waitFor(() => {
      const list = Array.from(document.querySelectorAll(".row"));
      return list.length >= 3 && list.length < (allRows?.length ?? 0) ? list : null;
    });
    assert("age_filter_30d_reduced_rows", Boolean(agedRows));

    const bunRow = agedRows?.find((r) => (r.textContent || "").includes(".bun/install/cache"));
    assert("bun_row_found", Boolean(bunRow));
    if (bunRow) {
      bunRow.click();
      await waitFor(() => (document.querySelector(".inspector")?.textContent || "").includes("<cache>/links/"));
      const text = document.querySelector(".inspector")?.textContent || "";
      assert(
        "bun_links_danger_warning",
        Boolean(document.querySelector(".inspector .callout.danger")) &&
          text.includes("<cache>/links/") &&
          text.includes("bun pm cache prune --dry-run")
      );
      await clickCopyButtons();
      assert(
        "bun_copy_cmds_safe",
        copiedCommands.includes("bun pm cache prune --dry-run") &&
          copiedCommands.every((c) => !c.includes("bun pm cache rm")),
        JSON.stringify(copiedCommands)
      );
    }

    const dirtyRow = agedRows?.find((r) => (r.textContent || "").includes("wt-dirty"));
    assert("dirty_wt_row_found", Boolean(dirtyRow));
    if (dirtyRow) {
      dirtyRow.click();
      await waitFor(() => (document.querySelector(".inspector")?.textContent || "").includes("wt-dirty"));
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

    const cleanRow = agedRows?.find((r) => (r.textContent || "").includes("repo-clean"));
    assert("clean_wt_row_found", Boolean(cleanRow));
    if (cleanRow) {
      cleanRow.click();
      await waitFor(() => (document.querySelector(".inspector")?.textContent || "").includes("repo-clean"));
      await clickCopyButtons();
      assert(
        "clean_wt_copy_remove_cmd",
        copiedCommands.some((c) => c.startsWith("git worktree remove ")),
        JSON.stringify(copiedCommands)
      );
    }
  } catch (err) {
    errors.push(String(err));
  }
  await reportResult({ ok: errors.length === 0, checks, copiedCommands, errors });
}

async function runHistoryVerification({ fixture, compareCalls }) {
  const { errors, checks, assert } = createCollector();
  try {
    const beforeId = fixture.history?.[1]?.id;
    const afterId = fixture.history?.[0]?.id;
    assert("history_real_go_fixture_present", Boolean(beforeId && afterId && fixture.historyDiff));

    const historyTab = await waitFor(() => findTab("Histórico"));
    assert("history_tab_found", Boolean(historyTab));
    historyTab?.click();

    const emptyTitle = await waitFor(() => document.querySelector(".history-empty-title")?.textContent);
    assert("history_empty_state_rendered", Boolean(emptyTitle && emptyTitle.includes("Nenhuma varredura")));

    document.querySelector(".history-empty .btn-primary")?.click();
    await waitFor(() => (findTab("Histórico")?.textContent || "").includes("1"));
    findTab("Histórico")?.click();

    const singleTitle = await waitFor(() => document.querySelector(".history-empty-title")?.textContent);
    assert("history_single_state_rendered", Boolean(singleTitle && singleTitle.includes("1 varredura salva")));

    document.querySelector(".history-empty .btn-primary")?.click();
    await waitFor(() => (findTab("Histórico")?.textContent || "").includes("2"));
    findTab("Histórico")?.click();

    const tableRows = await waitFor(() => {
      const list = Array.from(document.querySelectorAll(".diff-table tbody tr"));
      return list.length >= 1 ? list : null;
    });
    assert("history_diff_table_rendered_real_changes", Boolean(tableRows && tableRows.length >= 1));
    assert(
      "history_compare_auto_called",
      compareCalls.some((c) => c.beforeId === beforeId && c.afterId === afterId),
      JSON.stringify({ compareCalls, beforeId, afterId })
    );
    const tableText = (tableRows || []).map((el) => el.textContent || "").join(" | ");
    assert(
      "history_diff_shows_shrank_gradle_cache",
      tableText.includes(".gradle/caches") && tableText.includes("encolheu") && tableText.includes("-128"),
      tableText
    );
    const cardsText = Array.from(document.querySelectorAll(".summary-card"))
      .map((el) => el.textContent || "")
      .join(" | ");
    assert(
      "history_cards_show_reclaimed_space",
      cardsText.includes("-") && cardsText.includes("KiB"),
      cardsText
    );
  } catch (err) {
    errors.push(String(err));
  }
  await reportResult({ ok: errors.length === 0, checks, copiedCommands: [], errors });
}

export const SCENARIOS = {
  "ai-verify": runAiVerification,
  "runtime-verify": runRuntimeVerification,
  "pkg-verify": runPkgWorktreeVerification,
  "history-verify": runHistoryVerification
};

export async function runScreenshotMode(mode) {
  const startBtn = await waitFor(() => document.querySelector(".ring-center-btn"));
  startBtn?.click();
  await waitFor(() => document.querySelectorAll(".row").length > 0);
  if (mode === "critical") {
    Array.from(document.querySelectorAll(".row"))
      .find((r) => (r.textContent || "").includes("Docker"))
      ?.click();
  } else if (mode === "ai-hf") {
    Array.from(document.querySelectorAll(".row"))
      .find((r) => (r.textContent || "").includes("huggingface"))
      ?.click();
  } else if (mode === "ai-ollama") {
    Array.from(document.querySelectorAll(".row"))
      .find((r) => (r.textContent || "").includes("ollama-gui-override"))
      ?.click();
  } else {
    document.querySelector(".legend-btn")?.click();
  }
}
