# #026 — `dump-sweeper`: generalize beyond `.hprof`

| | |
|---|---|
| **Category** | Generalization |
| **Priority** | Low |
| **Complexity** | XL |
| **Status** | Open |
| **Depends on** | `#005` (more detection rules), `#011` (trash modes), `#020` (releases) |
| **Blocks** | — |

## Background

`heap-sweeper` solves a narrow problem well. The general problem — "find and clean crash dumps and large transient artifacts" — applies to many file types: Linux `core.*` files, Windows `*.dmp` / `*.minidump`, Node `*.heapsnapshot`, Python `pyspy.json` profiles, Go `*.pprof`, .NET `*.dmp`. A plugin-style architecture inside heap-sweeper, or a sibling project `dump-sweeper`, could cover them all without forking the codebase.

ROADMAP entry: *"extend beyond .hprof to any crash dump: core.*, *.dmp, *.minidump, Node *.heapsnapshot, etc. Evaluate as config-driven plugin system within heap-sweeper vs. separate fork."*

## Goals

- Decide between in-place plugins vs. separate `dump-sweeper` project
- Each "dump type" is a pluggable rule set: file patterns + detection heuristics + size/age semantics
- Backward compat: today's heap-sweeper behavior remains the default

## Acceptance criteria

- [ ] Design doc committed at `docs/design/026-dump-sweeper.md` covering:
  - Plugin vs. fork decision with rationale
  - File-pattern manifest format (likely the same JSON from `#001` / `#005`)
  - How rules are activated (CLI flag? config? auto-detect?)
- [ ] Reference plugin shipped for at least one new dump type (e.g., `core.*`)
- [ ] Architecture allows adding a new dump type with a single rule file, no code changes in core
- [ ] CLI mode `heap-sweeper --dump-type <type>` activates a specific plugin; `auto` activates all
- [ ] Tests cover at least two distinct dump types via plugin
- [ ] README documents how to write a custom plugin

## Implementation notes

Two architectural directions:

**Option A — In-place plugins inside heap-sweeper:**

- Rename project to `dump-sweeper` (breaking) OR keep `heap-sweeper` as the brand and treat `.hprof` as one plugin among many.
- Plugin file: `share/plugins/<name>.conf` with keys:
  ```
  name=core-dumps
  pattern=core.*
  app_detect_filename=^core\..*$
  app_detect_path=*/cores/*
  min_size_mb=10
  min_age_days=1
  ```
- Core engine reads all enabled plugins, runs scan, tags results by plugin.

**Option B — Separate `dump-sweeper` project:**

- New repo. Shares core scan/notify/schedule library via a `lib/` git submodule from heap-sweeper.
- heap-sweeper continues as `.hprof`-specific.
- More duplication, less coupling.

Recommend **Option A** because the engine is general — only the rules differ. The cost is a one-time rename / brand decision.

Files to touch / add (if Option A):

- `docs/design/026-dump-sweeper.md` (new, this ticket's main deliverable until decision)
- `share/plugins/hprof.conf` (extracted current behavior)
- `share/plugins/core-dumps.conf` (new — proof of concept)
- `lib/plugins.sh` (new) — plugin loader
- `lib/scan.sh`, `lib/detect.sh` — read from active plugins
- `bin/heap-sweeper` — `--dump-type` flag; consider rename to `dump-sweeper` with `heap-sweeper` shim
- `tests/plugins.bats` (new)
- `README.md` — rebrand or add "Supported dump types"

## Out of scope

- Implementing all dump types listed in ROADMAP at once — proof-of-concept with one new type is enough for this ticket
- Renaming related repos (e.g., Homebrew tap) before the design decision is made

## References

- ROADMAP.md section: `Generalization`
- Related: `#001`, `#005` (shared rules JSON), `#011` (trash modes generalize), `#018`–`#021` (distribution affected by rename)
