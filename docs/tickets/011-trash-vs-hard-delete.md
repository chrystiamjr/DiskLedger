# #011 — Configurable delete mode (trash vs hard)

| | |
|---|---|
| **Category** | UX |
| **Priority** | High |
| **Complexity** | M |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | `#010` (undo) |

## Background

`_hsweep_tui_perform_delete` and `_run_delete_older_than` both call `rm -f` today. That's irreversible. Most users would prefer "move to trash" as the default — it costs them nothing, gives them a recovery window, and unlocks the undo flow (`#010`).

ROADMAP entry: *"toggle between trash (safe default) and rm. Implementation differs per OS (trash CLI macOS, gio trash Linux)."*

## Goals

- New config key `delete_mode=trash` (default) or `hard`
- All deletion paths honor the setting
- Trash semantics work cross-platform without external dependencies, with graceful upgrades when better tools are installed

## Acceptance criteria

- [ ] `lib/config.sh` adds `delete_mode=trash` to defaults
- [ ] New module `lib/trash.sh` exposes `hsweep_trash_send <path>` (returns trashed-path on stdout)
- [ ] macOS trash implementation:
  - Prefer `trash` CLI if installed (`brew install trash`)
  - Fall back to AppleScript: `osascript -e 'tell app "Finder" to delete POSIX file "..."'`
- [ ] Linux trash implementation:
  - Prefer `trash-put` (trash-cli) if installed
  - Prefer `gio trash` if installed
  - Fall back to manual freedesktop spec: move to `~/.local/share/Trash/files/`, write `.trashinfo`
- [ ] All callers (`_hsweep_tui_perform_delete`, `_run_delete_older_than`, future compress→trash from `#009`) route through `hsweep_trash_send` when `delete_mode=trash`
- [ ] Audit log records mode: `DELETE` for hard, `TRASH` for trash; trashed-path included for `TRASH` (enables undo `#010`)
- [ ] Settings menu toggle for `delete_mode`
- [ ] `bats` test covers trash dispatch + fallback chain (mock `command -v` and assert correct command invoked)

## Implementation notes

Backend detection in `lib/trash.sh`:

```bash
hsweep_trash_detect_backend() {
  case "$HEAP_SWEEPER_OS" in
    Darwin)
      command -v trash >/dev/null && { echo trash-cli-macos; return; }
      echo applescript
      ;;
    Linux)
      command -v trash-put >/dev/null && { echo trash-cli-linux; return; }
      command -v gio >/dev/null && { echo gio; return; }
      echo freedesktop-manual
      ;;
  esac
}
```

For the freedesktop fallback, the trashinfo file is INI-format:

```
[Trash Info]
Path=/absolute/path/to/original
DeletionDate=2026-05-21T18:14:35
```

Collision handling: if `~/.local/share/Trash/files/<basename>` exists, append `_1`, `_2`, etc. The `Path=` entry preserves the true original location.

Files to touch / add:

- `lib/trash.sh` (new)
- `lib/config.sh` — `delete_mode` default
- `lib/tui.sh` `_hsweep_tui_perform_delete` — route through `hsweep_trash_send` when mode=trash; update log writer
- `lib/tui.sh` `hsweep_tui_settings_menu` — add toggle option
- `bin/heap-sweeper` `_run_delete_older_than` — same routing
- `tests/trash.bats` (new)
- `README.md` — document modes

## Out of scope

- Custom trash locations
- Bypass for files inside `$TRASH_DIR` (don't double-trash)
- Permanent delete from trash (separate `--empty-trash` could be a follow-up)

## References

- ROADMAP.md section: `UX`
- FreeDesktop Trash spec: https://specifications.freedesktop.org/trash-spec/trashspec-1.0.html
- macOS `trash` CLI: https://github.com/sindresorhus/macos-trash
- trash-cli (Linux): https://github.com/andreafrancia/trash-cli
- Related: `#010` (undo consumer)
