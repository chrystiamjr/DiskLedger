# #016 — Slack / generic webhook notifications

| | |
|---|---|
| **Category** | Notifications |
| **Priority** | Medium |
| **Complexity** | M |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | — |

## Background

For shared dev environments and team-owned servers, notifying a Slack channel beats notifying a single user. A generic webhook (HTTP POST with JSON body) covers Slack, Discord, Mattermost, Teams, and custom endpoints with one implementation.

ROADMAP entry: *"for server / shared dev environments."*

## Goals

- Webhook URL configured in `config.conf`
- Webhook tier added to existing 3-tier notification chain
- Slack incoming-webhook format works out of the box; custom payload template supported

## Acceptance criteria

- [ ] `lib/notify.sh` adds `webhook` to `hsweep_notify_detect_backend` priority chain when `notify_webhook_url` is set
- [ ] New config keys:
  - `notify_webhook_url=` (empty disables)
  - `notify_webhook_format=slack` (slack / discord / generic)
- [ ] HTTP POST via `curl` (already an implicit dep — Linux ships it, macOS bundles it)
- [ ] Payload templates per format match each service's expected schema
- [ ] Errors (non-2xx) logged but don't crash the scan
- [ ] `bats` test uses a local `nc -l` listener (or `curl` PATH shim) to verify payload shape per format
- [ ] `heap-sweeper --setup-notifications` lists webhook backend if URL configured

## Implementation notes

Wire as a tier-0 (highest priority) backend when `notify_webhook_url` is non-empty, since webhooks tend to be the most reliable in headless setups:

```bash
hsweep_notify_detect_backend() {
  if [[ -n "$(hsweep_config_get notify_webhook_url 2>/dev/null)" ]]; then
    echo "webhook"; return
  fi
  # ... existing logic
}
```

Payload templates:

- Slack: `{"text": "<body>"}`
- Discord: `{"content": "<body>"}`
- Generic: `{"title": "<title>", "body": "<body>", "host": "<hostname>"}`

`hsweep_notify_send` and `hsweep_notify_send_interactive` both gain a `webhook` branch. For interactive, no clickable buttons (webhooks are one-way), so degrade gracefully — include the `heap-sweeper --review` instruction in the body.

Files to touch:

- `lib/notify.sh` — add backend detection + send branches
- `lib/config.sh` — `notify_webhook_url` + `notify_webhook_format` defaults
- `lib/tui.sh` — Notifications submenu adds webhook URL + format options
- `tests/notify.bats` (new) — payload shape per format
- `README.md` — Slack incoming-webhook setup walkthrough

## Out of scope

- Slack OAuth app (incoming-webhook URL is enough; users who want OAuth can write a custom format)
- Authenticated webhooks (could be follow-up with `notify_webhook_auth_header`)
- Retry on transient HTTP failures (notify-and-forget for v1)

## References

- ROADMAP.md section: `Notifications`
- Slack incoming webhooks: https://api.slack.com/messaging/webhooks
- Discord webhooks: https://discord.com/developers/docs/resources/webhook
- Related: `#015` (email digest is the email-shop analogue)
