# #013 — TUI themes / color schemes

| | |
|---|---|
| **Category** | UX |
| **Priority** | Low |
| **Complexity** | S |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | — |

## Background

`lib/format.sh` already gates colors behind `hsweep_init_colors` and respects `color_output=auto|always|never`. Adding swappable themes is a small extension: define a small set of named palettes (`default`, `solarized-light`, `solarized-dark`, `nord`, `monochrome`) and let the user pick one in Settings.

ROADMAP entry: *"user-configurable color schemes."*

## Goals

- Built-in palettes shipped in `lib/format.sh` (or `share/themes/*.sh`)
- Switch via Settings menu and `--config set theme <name>`
- Falls back to `default` if theme unknown

## Acceptance criteria

- [ ] New config key `theme=default` in `hsweep_config_defaults`
- [ ] At least 4 built-in themes (`default`, `solarized-light`, `solarized-dark`, `monochrome`)
- [ ] `lib/format.sh` `hsweep_init_colors` (or new `hsweep_init_theme`) loads the palette
- [ ] Settings menu has a "Theme" option with submenu listing available themes
- [ ] `heap-sweeper --themes` lists available themes (text + a sample preview)
- [ ] `bats` test asserts setting an unknown theme falls back to `default` with a warning

## Implementation notes

Refactor `hsweep_init_colors` so color-enablement (auto/always/never) and palette loading are separate concerns:

```bash
hsweep_init_colors "$mode"
hsweep_init_theme  "$theme_name"
```

Themes can live as small files in `share/themes/`:

```
share/themes/default.sh
share/themes/solarized-dark.sh
share/themes/monochrome.sh
```

Each defines `C_BOLD`, `C_RED`, etc. as ANSI sequences. `hsweep_init_theme` sources the matching file (with allowlist to prevent path traversal).

Files to touch / add:

- `lib/format.sh` — refactor color init; add theme dispatcher
- `share/themes/*.sh` (new) — palette files
- `lib/config.sh` — `theme` default
- `lib/tui.sh` — Settings submenu entry
- `bin/heap-sweeper` — `--themes` listing flag
- `tests/theme.bats` (new)

## Out of scope

- Per-element granular color overrides (use whole theme file as the unit)
- 256-color or true-color palettes beyond ANSI 16 (could be follow-up)
- Live theme reload during TUI (require restart for simplicity)

## References

- ROADMAP.md section: `UX`
- Solarized palette: https://ethanschoonover.com/solarized/
