# #017 — macOS Focus / DND awareness

| | |
|---|---|
| **Category** | Notifications |
| **Priority** | Low |
| **Complexity** | S |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | — |

## Background

Scheduled scans send desktop notifications. If the user has macOS Focus mode (formerly Do Not Disturb) enabled, those notifications get suppressed by the OS but still consume our "we sent a thing" state, meaning the user never sees them and the next scan might re-notify the same items. Detecting Focus state lets us either skip sending or downgrade to log-only, queueing for later.

ROADMAP entry: *"suppress notifications during DND / Focus."*

## Goals

- Detect when macOS Focus is active
- Skip or defer notification when in Focus
- Optionally queue suppressed notifications and re-emit when Focus ends
- Linux equivalent (GNOME/KDE DND) addressed but lower priority

## Acceptance criteria

- [ ] `lib/notify.sh` adds `hsweep_notify_dnd_active` returning 0 (active) or 1 (inactive)
- [ ] macOS detection via `defaults read ~/Library/Preferences/com.apple.controlcenter.plist` or `~/Library/DoNotDisturb/DB/Assertions.json` (Sonoma+) — pick one that works on Ventura/Sonoma/Sequoia
- [ ] Linux detection via `gsettings get org.gnome.desktop.notifications show-banners` (GNOME) or `qdbus` (KDE)
- [ ] When DND active, `hsweep_notify_send_interactive` falls back to log-only and writes a deferred-notification record
- [ ] On next non-DND scan, deferred records are flushed (combined into a single "X dumps found over last N scans" notification)
- [ ] Config key `respect_dnd=true` (default true)
- [ ] `bats` test mocks `defaults` (PATH shim) and asserts skip behavior

## Implementation notes

macOS DND detection is annoyingly inconsistent across versions. On Sonoma+, `~/Library/DoNotDisturb/DB/Assertions.json` contains active assertions. Use a guarded read:

```bash
_hsweep_macos_dnd_active() {
  local f="$HOME/Library/DoNotDisturb/DB/Assertions.json"
  [[ -f "$f" ]] || return 1
  # Look for an active assertion entry
  grep -q '"endDate"' "$f" 2>/dev/null
}
```

(Will need refinement; macOS may change this format.)

Deferred queue lives at `$HEAP_SWEEPER_CACHE_DIR/deferred-notifications.tsv` — one row per suppressed notification. On next send attempt with DND inactive, flush + clear.

Files to touch:

- `lib/notify.sh` — `hsweep_notify_dnd_active` + deferred queue logic
- `lib/config.sh` — `respect_dnd` default
- `tests/notify-dnd.bats` (new)
- `README.md`

## Out of scope

- iOS / iPadOS (not applicable)
- Calendar/Schedule-based DND parsing (rely on OS state only)
- Granular DND profiles (Work, Personal, etc.)

## References

- ROADMAP.md section: `Notifications`
- macOS DND assertions: https://developer.apple.com/documentation/usernotifications
