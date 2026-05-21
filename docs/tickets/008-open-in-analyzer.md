# #008 — Open dump in analyzer (MAT / VisualVM)

| | |
|---|---|
| **Category** | Analysis |
| **Priority** | Medium |
| **Complexity** | M |
| **Status** | Open |
| **Depends on** | `#006` (loose — JVM version helps pick a compatible analyzer) |
| **Blocks** | — |

## Background

Sometimes a `.hprof` is interesting enough to investigate before deleting. Today the user has to exit the TUI, copy the path, and open it in MAT or VisualVM by hand. A keyboard shortcut in the review table that launches an analyzer with the current row's file streamlines this.

ROADMAP entry: *"keyboard shortcut 'open in Eclipse MAT / VisualVM' before deleting, for last-minute investigation."*

## Goals

- New TUI command `i <num>` (inspect) opens row N in the configured analyzer
- Configurable analyzer (`mat` / `visualvm` / custom command)
- Graceful error if analyzer not installed

## Acceptance criteria

- [ ] `lib/tui.sh` review loop accepts `i <num>` and dispatches to `hsweep_analyzer_open <path>`
- [ ] New module `lib/analyzer.sh` exposes:
  - `hsweep_analyzer_detect` → `mat | visualvm | jhat | none`
  - `hsweep_analyzer_open <path>` → launches the analyzer in the background
- [ ] Per-platform launch:
  - macOS: `open -a "MemoryAnalyzer" <path>` or `open -a "VisualVM" <path>`
  - Linux: `xdg-open` or direct binary invocation if found
- [ ] Config keys in `hsweep_config_defaults`:
  - `analyzer_preference=auto` (auto / mat / visualvm / custom)
  - `analyzer_command=` (used when `analyzer_preference=custom`)
- [ ] Help text in TUI commands lists the `i <num>` shortcut
- [ ] `bats` test mocks `command -v` and asserts correct dispatch per preference

## Implementation notes

Detection order for `auto`:

1. Eclipse MAT — `command -v mat` (Linux) or `[ -d "/Applications/mat.app" ]` (macOS)
2. VisualVM — `command -v visualvm` or `[ -d "/Applications/VisualVM.app" ]`
3. `jhat` — bundled with older JDK versions
4. None — print error and suggest install

Pair with `#006`: if JVM version is detected and the user's MAT is too old for that JVM, warn ("MAT 1.8 does not support JDK 17 dumps; install MAT 1.13+").

Files to touch / add:

- `lib/analyzer.sh` (new)
- `lib/tui.sh` — extend review loop dispatcher, update help text
- `lib/config.sh` — add `analyzer_preference` + `analyzer_command` defaults
- `bin/heap-sweeper` — no changes (purely TUI-driven)
- `tests/analyzer.bats` (new)
- `README.md` — document keyboard shortcut + supported analyzers

## Out of scope

- Bundling MAT/VisualVM (way too heavy)
- Web-based analyzers
- Auto-analysis (extract OOM cause without user interaction)

## References

- ROADMAP.md section: `Analysis (not just cleanup)`
- Eclipse MAT: https://eclipse.dev/mat/
- VisualVM: https://visualvm.github.io/
- Related: `#006` (JVM version → analyzer compatibility hints)
