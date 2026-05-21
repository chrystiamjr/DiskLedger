# #002 — BSD / FreeBSD compatibility

| | |
|---|---|
| **Category** | Platform & portability |
| **Priority** | Low |
| **Complexity** | M |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | — |

## Background

The codebase branches on `$(uname)` between `Darwin` and Linux, treating anything else as Linux. FreeBSD/OpenBSD/NetBSD have BSD `find` and `stat` (similar to macOS but not identical) and lack `notify-send` and `systemctl`. Running there today probably half-works.

ROADMAP entry: *"adjust find/stat differences if there's demand."*

## Goals

- Explicit FreeBSD branch in `HEAP_SWEEPER_OS` handling
- Scan, detect, and format pipelines pass on FreeBSD
- Scheduler degrades gracefully (cron fallback)
- Notifications degrade gracefully (log-only or libnotify if installed)

## Acceptance criteria

- [ ] `lib/format.sh` `hsweep_file_size_bytes` + `hsweep_file_mtime_epoch` work on FreeBSD
- [ ] `lib/scan.sh` prune args correctly exclude BSD-specific system paths (`/usr/obj`, etc.)
- [ ] `lib/schedule.sh` `hsweep_schedule_detect_backend` returns `cron` on FreeBSD (no launchd, no user systemd)
- [ ] `lib/notify.sh` returns `log-only` on FreeBSD by default; documents how to install `libnotify` via pkg
- [ ] CI gains a FreeBSD VM job (e.g., via `vmactions/freebsd-vm` action) running shellcheck + bats
- [ ] README mentions FreeBSD status in "Requirements"

## Implementation notes

The OS dispatcher today is binary (`Darwin` vs anything else). Switch to a 3-way:

```bash
case "$HEAP_SWEEPER_OS" in
  Darwin) ... ;;
  Linux)  ... ;;
  FreeBSD|OpenBSD|NetBSD) ... ;;
esac
```

Specifically:

- `stat -f '%z' file` works on FreeBSD just like macOS, so the macOS branch is reusable for size/mtime.
- `find` on BSD differs subtly on `-mtime` boundary handling but `-mtime +N` is portable.
- BSD `mktemp` doesn't accept `-t pattern` — already use `-t` so re-test on FreeBSD; may need `mktemp -p $TMPDIR pattern.XXXXXX`.

Files to touch:

- `lib/format.sh` — extend `HEAP_SWEEPER_OS` case to alias FreeBSD with Darwin for `stat` semantics.
- `lib/scan.sh` `_hsweep_scan_prune_args` — add BSD exclusions branch.
- `lib/schedule.sh` `hsweep_schedule_detect_backend` — handle FreeBSD explicitly.
- `lib/notify.sh` `hsweep_notify_detect_backend` — try `notify-send` on FreeBSD too (it exists via pkg).
- `.github/workflows/ci.yml` — new job `bats-freebsd` using `vmactions/freebsd-vm`.

## Out of scope

- AIX, Solaris, illumos — separate ticket if demand exists
- BSD-specific Trash semantics (handled in #011)

## References

- ROADMAP.md section: `Platform & portability`
- vmactions/freebsd-vm: https://github.com/vmactions/freebsd-vm
- Related ticket: `#001` (same dispatcher refactor benefits both)
