# #015 — Email digest

| | |
|---|---|
| **Category** | Notifications |
| **Priority** | Medium |
| **Complexity** | M |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | — |

## Background

`lib/notify.sh` already has an email fallback in `_hsweep_notify_log_fallback` (sends one line via `mail` when `notify_email` is configured). That covers the "no GUI available" case. A separate, deliberate "weekly digest" mode would email a summary at a fixed cadence regardless of GUI availability — useful for server installs and headless dev boxes where the user doesn't want to log in to find out heap dumps are piling up.

ROADMAP entry: *"weekly summary email, even without action taken."*

## Goals

- Opt-in weekly digest scheduled separately from the scan
- Email contains the same content as `--stats` (`#007`)
- Reuses existing `notify_email` config

## Acceptance criteria

- [ ] New CLI mode `heap-sweeper --email-digest` runs a scan, formats the `--stats` output, sends via `mail`
- [ ] Scheduler menu adds "Enable weekly email digest" option (separate from main scheduled scan)
- [ ] `lib/schedule.sh` handles two scheduled jobs: the regular scan and the digest, each with its own interval
- [ ] Digest skips sending if `notify_email` is empty (clear error in interactive flow)
- [ ] Digest HTML email optional (`email_format=text|html`, default text)
- [ ] `bats` test mocks `mail` (PATH shim) and asserts subject + body content

## Implementation notes

The existing single-schedule design assumes one job per backend. Extending it requires either:

- Multiple launchd labels / systemd units (e.g., `com.envolvosystems.heap-sweeper-digest`)
- A single scheduled job that dispatches to multiple "tasks" based on time-of-week

Recommend the first: each schedule type gets its own unit. `lib/schedule.sh` needs to grow a `schedule_kind` parameter (`scan` or `digest`) on all enable/disable/status calls.

Content reuses `hsweep_scan_stats text` (or `html` after `#007` ships) for body.

Files to touch / add:

- `lib/schedule.sh` — parametrize backend functions by job kind
- `bin/heap-sweeper` — `--email-digest` flag + `_run_email_digest`
- `lib/notify.sh` — extract email-sending into a reusable `hsweep_notify_email_send <subject> <body>` helper
- `lib/tui.sh` — new entry in Schedule menu
- `share/launchd.plist.template` + systemd templates — make Label parameterizable
- `tests/email-digest.bats` (new)
- `README.md`

## Out of scope

- SMTP support beyond local `mail` command (separate ticket if needed; users with SMTP-only setups can rely on `sendmail`/`msmtp` shims)
- HTML email styling beyond a basic table

## References

- ROADMAP.md section: `Notifications`
- Related: `#007` (stats output reused as digest body), `#016` (Slack/webhook is the GUI-shop analogue)
