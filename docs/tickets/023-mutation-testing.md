# #023 — Mutation testing

| | |
|---|---|
| **Category** | Quality |
| **Priority** | Low |
| **Complexity** | M |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | — |

## Background

Coverage measures execution; mutation testing measures whether tests *detect* changes. For a bash codebase the tooling is sparse — no equivalent of Stryker or Pitest — but small custom mutators can be effective for the parts of the codebase where logic is concentrated (`lib/scan.sh` filters, `lib/detect.sh` rules, `lib/notify.sh` threshold logic).

ROADMAP entry: *"optional, low priority."*

## Goals

- Lightweight mutation runner that applies known mutations and re-runs bats
- Surface tests that pass on every mutation (sign of weak assertions)
- Run on-demand (`make mutate`) rather than per-PR (too slow)

## Acceptance criteria

- [ ] `scripts/mutate.sh` (new) applies a set of mutations to bash source and re-runs bats per mutation
- [ ] Mutations include:
  - Numeric comparisons: `<` ↔ `<=`, `>` ↔ `>=`
  - Boolean: `&&` ↔ `||`
  - String comparisons: `=` ↔ `!=`
  - Negation: insert / remove `!`
- [ ] Reports surviving mutations (tests pass when they shouldn't) to a `mutation-report.tsv`
- [ ] Optional CI job `mutation-weekly` runs on schedule (cron-style) and posts results
- [ ] Documented as **opt-in** in `tests/README.md`

## Implementation notes

Bash mutation has to be careful: mutating a line that breaks the script's syntax entirely just produces a script that fails to load, not a useful signal. Use a curated mutation list per file:

```
lib/scan.sh:line=42:from=>=:to=<
lib/notify.sh:line=88:from=&&:to=||
```

`scripts/mutate.sh` reads this manifest, applies one mutation at a time, runs bats, restores, records survival.

Realistically high-value targets:

- `hsweep_notify_should_send` — threshold comparisons
- `hsweep_scan_run` — min_age / min_size comparisons
- `_hsweep_detect_by_filename` — case statement order

Skip mutations on TUI code (interactive, hard to test).

Files to add:

- `scripts/mutate.sh` (new)
- `tests/mutations.manifest` (new) — curated mutation list
- `tests/README.md` (new) — testing strategy doc, includes mutation usage
- `.github/workflows/mutation.yml` (optional cron job)

## Out of scope

- Automatic mutation discovery (too noisy in bash)
- Mutation of comments or strings
- Mutation in critical-path scripts (`bin/heap-sweeper` arg parsing)

## References

- ROADMAP.md section: `Quality`
- Stryker: https://stryker-mutator.io/ (concepts, not implementation)
- Related: `#022` (coverage and mutation are complementary signals)
