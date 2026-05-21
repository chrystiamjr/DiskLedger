# #007 — Quick stats mode (`--stats`)

| | |
|---|---|
| **Category** | Analysis |
| **Priority** | Medium |
| **Complexity** | S |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | — |

## Background

Sometimes the user doesn't want to delete anything — they just want to know how bad it is. Today they have to run `--scan-only` and pipe through `awk` themselves. A `--stats` flag offers a one-shot summary: total count + size, top 10 largest, distribution by app, distribution by age bucket.

ROADMAP entry: *"`heap-sweeper --stats` summary outside TUI: top 10 largest, distribution by app, distribution by age."*

## Goals

- Single-flag summary view
- Output is human-readable by default; `--stats --json` for machine consumption
- Works with current cache (no rescan needed if a recent scan exists)

## Acceptance criteria

- [ ] `heap-sweeper --stats` prints:
  - Total count + total size
  - Top 10 largest files (size, age, app, path)
  - Distribution by app (count + total size per app, sorted desc)
  - Distribution by age bucket (`<7d`, `7-30d`, `30-90d`, `>90d`)
- [ ] `heap-sweeper --stats --json` emits structured JSON with the same data
- [ ] Reuses cached scan if `--stats --cached` and cache exists; else runs a fresh scan
- [ ] `bats` test asserts presence of each section in plain output and valid JSON structure in JSON output

## Implementation notes

New function `hsweep_scan_stats` consuming TSV on stdin, emitting either text or JSON:

```bash
hsweep_scan_stats() {
  local format="${1:-text}"  # text | json
  # awk reads TSV columns: size mtime app path
  # accumulate totals + by-app + by-age-bucket
  # sort + print
}
```

Plain text uses `column -t` for alignment. JSON uses `printf` (no `jq` dep). Validate JSON shape with `python3 -m json.tool` in tests (or `jq` if installed).

Files to touch:

- `lib/scan.sh` — add `hsweep_scan_stats` function
- `bin/heap-sweeper` — `--stats` flag + `--json` modifier + `--cached` modifier
- `tests/scan.bats` (or new `tests/stats.bats`) — fixture TSV → assert sections
- `README.md` — example output

## Out of scope

- Historical trend stats (would require persisting scan snapshots — separate ticket)
- Per-folder breakdown (could be added later)

## References

- ROADMAP.md section: `Analysis (not just cleanup)`
- awk distribution recipes for refs
