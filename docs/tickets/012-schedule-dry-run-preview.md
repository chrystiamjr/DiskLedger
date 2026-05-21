# #012 — Schedule dry-run preview

| | |
|---|---|
| **Category** | UX |
| **Priority** | Medium |
| **Complexity** | S |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | — |

## Background

When a user enables the scheduler in `hsweep_tui_schedule_menu`, they accept a black box: "every N days, something happens." If it later notifies them, they may not remember why. Showing a dry-run preview at the moment of enabling tells them exactly which folders will be scanned, which thresholds will trigger, and what a notification will look like.

ROADMAP entry: *"when configuring schedule, show 'next run will scan X, Y, Z paths and notify if total exceeds N MB'."*

## Goals

- Before enabling a schedule, show:
  - Paths it will scan (from current config)
  - Filters that apply (min age/size)
  - Notification threshold (when it'd fire)
  - A snapshot of what *would* be found right now (count + size)
- User can accept or cancel after preview
- Same preview accessible standalone via `heap-sweeper --schedule preview`

## Acceptance criteria

- [ ] New CLI subcommand: `heap-sweeper --schedule preview` runs a one-shot scan, prints the summary, exits without enabling/changing anything
- [ ] `hsweep_tui_schedule_menu` enable flow:
  1. User picks 7/14/30/custom days
  2. Tool prints the preview (paths, filters, thresholds, current snapshot)
  3. Prompt: `Enable? [y/N]`
  4. Only if y, call `hsweep_schedule_enable`
- [ ] Preview output is identical between TUI flow and CLI subcommand (shared helper)
- [ ] `bats` test asserts the preview lists every configured path

## Implementation notes

Shared helper:

```bash
hsweep_schedule_preview() {
  printf 'Scheduled scan preview\n'
  printf '======================\n\n'

  printf 'Paths to scan:\n'
  while IFS= read -r p; do
    [[ -n "$p" ]] && printf '  - %s\n' "$p"
  done < <(hsweep_config_scan_paths)

  printf '\nFilters:\n'
  printf '  Minimum age:  %s days\n' "$(hsweep_config_get min_age_days)"
  printf '  Minimum size: %s MB\n' "$(hsweep_config_get min_size_mb)"

  printf '\nNotification thresholds:\n'
  printf '  At least %s file(s) AND %s MB total\n' \
    "$(hsweep_config_get notification_threshold_count)" \
    "$(hsweep_config_get notification_threshold_size_mb)"

  printf '\nCurrent snapshot:\n'
  local tsv count total
  tsv="$(hsweep_scan_run)"
  count="$(printf '%s\n' "$tsv" | hsweep_scan_count)"
  total="$(printf '%s\n' "$tsv" | hsweep_scan_total_size)"
  printf '  %s file(s) match; %s total\n' "$count" "$(hsweep_format_size "$total")"
  if hsweep_notify_should_send "$count" "$total"; then
    printf '  → Would notify if scheduled run happened now.\n'
  else
    printf '  → Would NOT notify (below threshold).\n'
  fi
}
```

Files to touch:

- `lib/schedule.sh` — add `hsweep_schedule_preview` function
- `lib/tui.sh` — call preview before invoking `hsweep_schedule_enable`
- `bin/heap-sweeper` — `_run_schedule` accepts `preview` subcommand
- `tests/schedule.bats` (new or extend) — preview output coverage
- `README.md`

## Out of scope

- Predicting "next 7 day projection" based on historical scans
- Calendar visualization

## References

- ROADMAP.md section: `UX`
