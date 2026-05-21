# #010 — Undo last delete (`--undo`)

| | |
|---|---|
| **Category** | UX |
| **Priority** | High |
| **Complexity** | M |
| **Status** | Open |
| **Depends on** | `#011` (trash-vs-hard-delete — undo only works if files went to trash) |
| **Blocks** | — |

## Background

A `d` confirmation in the TUI is the only safety net today. If the user fat-fingers, the dumps are gone. A `heap-sweeper --undo` command that restores the most recent batch of deletions from the OS trash gives a real safety net — and reduces hesitancy to use the tool aggressively.

ROADMAP entry: *"restores last batch from ~/.Trash (macOS) / freedesktop trash spec (Linux). Implies moving to trash by default instead of rm."*

## Goals

- After a delete, `heap-sweeper --undo` restores every file in the most recent batch to its original location
- Restores by replaying the audit log + reading from the trash
- Fails clearly if any file is no longer in the trash (user emptied it)

## Acceptance criteria

- [ ] `heap-sweeper --undo` reads the most recent `cleanup-YYYY-MM-DD.log` and processes the last batch (consecutive lines with the same operation timestamp tolerance window)
- [ ] For each path, finds the trashed copy and restores it to the original location
  - macOS: trashed file lives in `~/.Trash/<original_basename>` (with rename collisions handled by macOS automatically)
  - Linux: freedesktop spec at `~/.local/share/Trash/files/<basename>` with metadata at `~/.local/share/Trash/info/<basename>.trashinfo`
- [ ] If a file is already restored at the original path, skip with warning
- [ ] If a file is missing from trash, report and continue with others
- [ ] After successful undo, append `UNDO` entries to today's audit log
- [ ] Honors `delete_mode=hard` (refuses to undo when files were `rm`'d, with clear message)
- [ ] `bats` test using a controlled trash dir + audit log fixture

## Implementation notes

Define a "batch" as a contiguous run of `DELETE` log entries whose timestamps differ by < 60 seconds (matches a single TUI confirmation), with no other operations between.

New module `lib/undo.sh`:

```bash
hsweep_undo_last_batch() {
  # 1. Find latest cleanup log
  # 2. Extract last batch
  # 3. For each path, find in trash + restore
  # 4. Log UNDO entries
}
```

Trash path resolution:

- macOS: simplest. `~/.Trash/<basename>` — collisions show as `<basename> 2` etc.; we record the actual trashed name in the audit log when deleting (extend log format).
- Linux: `xdg-trash` standard. `info/<basename>.trashinfo` is INI-format with `Path=` and `DeletionDate=` keys.

To make undo reliable, **extend the audit log format** to record the trashed-file path:

```
2026-05-21T18:14:35Z DELETE /tmp/foo/heap.hprof 12582912 PhpStorm	TRASHED:/Users/me/.Trash/heap.hprof
```

(Tab separator before `TRASHED:` keeps backward compat — old lines parse the same way; new lines have the extra field.)

Files to touch / add:

- `lib/undo.sh` (new)
- `lib/tui.sh` `_hsweep_tui_log_delete` — append `TRASHED:` field when `delete_mode=trash`
- `bin/heap-sweeper` — `--undo` flag + `_run_undo` function (`--undo --dry-run` lists what would be restored)
- `tests/undo.bats` (new)
- `README.md` — document workflow + caveat

## Out of scope

- Undoing a `--delete-older-than` headless run if `delete_mode=hard` (impossible, by design)
- Undoing multiple batches in one go (`--undo --batches 3` could be a follow-up)
- Restoring to a different location

## References

- ROADMAP.md section: `UX`
- FreeDesktop Trash spec: https://specifications.freedesktop.org/trash-spec/trashspec-1.0.html
- Related: `#011` (trash mode is a prerequisite)
