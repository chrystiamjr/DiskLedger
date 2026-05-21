#!/usr/bin/env bash
# lib/notify.sh — cross-platform notification (3 tiers)
#
# Tier 1: interactive (terminal-notifier on macOS, notify-send --action on Linux)
# Tier 2: informative native (osascript / notify-send)
# Tier 3: fallback log + optional email
#
# Source guard.
[[ -n "${_HEAP_SWEEPER_NOTIFY_LOADED:-}" ]] && return 0
_HEAP_SWEEPER_NOTIFY_LOADED=1

HEAP_SWEEPER_APP_LABEL="heap-sweeper"

# Detect best available notification backend.
# Echoes one of: terminal-notifier | notify-send-actions | osascript | notify-send | log-only
hsweep_notify_detect_backend() {
  case "$HEAP_SWEEPER_OS" in
    Darwin)
      if command -v terminal-notifier >/dev/null 2>&1; then
        echo "terminal-notifier"; return
      fi
      if command -v osascript >/dev/null 2>&1; then
        echo "osascript"; return
      fi
      ;;
    Linux)
      if command -v notify-send >/dev/null 2>&1; then
        if notify-send --capabilities 2>/dev/null | grep -q actions; then
          echo "notify-send-actions"; return
        fi
        echo "notify-send"; return
      fi
      ;;
  esac
  echo "log-only"
}

# Pick effective backend honoring config notification_mode.
hsweep_notify_effective_backend() {
  local mode
  mode="$(hsweep_config_get notification_mode 2>/dev/null || echo auto)"
  local detected
  detected="$(hsweep_notify_detect_backend)"

  case "$mode" in
    disabled)
      echo "none"
      ;;
    silent)
      echo "log-only"
      ;;
    informative)
      # Downgrade interactive backends to non-interactive.
      case "$detected" in
        terminal-notifier|osascript) echo "osascript" ;;
        notify-send-actions|notify-send) echo "notify-send" ;;
        *) echo "$detected" ;;
      esac
      ;;
    auto|*)
      echo "$detected"
      ;;
  esac
}

# Append fallback notification to log file.
_hsweep_notify_log_fallback() {
  local title="$1" body="$2"
  hsweep_config_init_dirs
  local logf="$HEAP_SWEEPER_STATE_DIR/notifications.log"
  printf '%s [%s] %s\n' "$(hsweep_iso_timestamp)" "$title" "$body" >> "$logf"

  local email
  email="$(hsweep_config_get notify_email 2>/dev/null || echo "")"
  if [[ -n "$email" ]] && command -v mail >/dev/null 2>&1; then
    printf '%s\n' "$body" | mail -s "[$HEAP_SWEEPER_APP_LABEL] $title" "$email" 2>/dev/null || true
  fi
}

# Decide whether to send a notification given current scan totals + config thresholds.
# Args: count total_size_bytes
# Exit code: 0 = should notify, 1 = should not.
hsweep_notify_should_send() {
  local count="${1:-0}"
  local size="${2:-0}"
  local min_count min_size_mb min_size_bytes
  min_count="$(hsweep_config_get notification_threshold_count 2>/dev/null || echo 0)"
  min_size_mb="$(hsweep_config_get notification_threshold_size_mb 2>/dev/null || echo 0)"
  min_size_bytes=$(( min_size_mb * 1024 * 1024 ))

  if (( count >= min_count )) && (( size >= min_size_bytes )); then
    return 0
  fi
  return 1
}

# Send a non-interactive notification.
# Args: title body
hsweep_notify_send() {
  local title="$1" body="$2"
  local backend
  backend="$(hsweep_notify_effective_backend)"

  case "$backend" in
    none)
      return 0
      ;;
    terminal-notifier)
      terminal-notifier -title "$title" -message "$body" -sender "com.envolvosystems.heap-sweeper" >/dev/null 2>&1 \
        || _hsweep_notify_log_fallback "$title" "$body"
      ;;
    osascript)
      osascript -e "display notification \"${body//\"/\\\"}\" with title \"${title//\"/\\\"}\"" >/dev/null 2>&1 \
        || _hsweep_notify_log_fallback "$title" "$body"
      ;;
    notify-send-actions|notify-send)
      notify-send "$title" "$body" >/dev/null 2>&1 \
        || _hsweep_notify_log_fallback "$title" "$body"
      ;;
    log-only|*)
      _hsweep_notify_log_fallback "$title" "$body"
      ;;
  esac
}

# Send an interactive notification with "Clean now" / "Dismiss" buttons.
# Falls back to non-interactive if backend doesn't support actions.
# Args: title body
# Side effect on user action: when "Clean now" clicked, opens terminal running `heap-sweeper --review`.
hsweep_notify_send_interactive() {
  local title="$1" body="$2"
  local backend
  backend="$(hsweep_notify_effective_backend)"
  local self
  self="$(command -v heap-sweeper || echo heap-sweeper)"

  case "$backend" in
    none)
      return 0
      ;;
    terminal-notifier)
      # Synchronous dialog with action buttons (macOS).
      local choice
      choice="$(terminal-notifier \
        -title "$title" \
        -message "$body" \
        -actions "Clean now,Dismiss" \
        -dropdownLabel "Action" \
        -timeout 60 \
        2>/dev/null || true)"
      if [[ "$choice" == "Clean now" ]]; then
        # Open Terminal with review command.
        if [[ "$HEAP_SWEEPER_OS" == "Darwin" ]]; then
          osascript -e "tell application \"Terminal\" to do script \"$self --review\"" >/dev/null 2>&1 || true
        fi
      fi
      ;;
    notify-send-actions)
      # notify-send -A returns the action key chosen.
      local choice
      choice="$(notify-send -A clean=Clean -A dismiss=Dismiss "$title" "$body" 2>/dev/null || true)"
      if [[ "$choice" == "clean" ]]; then
        if command -v x-terminal-emulator >/dev/null 2>&1; then
          x-terminal-emulator -e "$self --review" >/dev/null 2>&1 &
        elif command -v gnome-terminal >/dev/null 2>&1; then
          gnome-terminal -- "$self" --review >/dev/null 2>&1 &
        fi
      fi
      ;;
    *)
      # Fall back to informative notification, appending an instruction.
      hsweep_notify_send "$title" "$body — run 'heap-sweeper --review' to clean."
      ;;
  esac
}

# Interactive helper: detect backend, suggest install if subpar, test send.
hsweep_notify_setup() {
  local backend
  backend="$(hsweep_notify_detect_backend)"

  printf 'Detected notification backend: %s\n\n' "$backend"

  case "$backend" in
    terminal-notifier|notify-send-actions)
      printf '%s\n' "✓ Full interactive notifications supported."
      ;;
    osascript)
      printf '%s\n' "ℹ Native macOS notifications work, but interactive buttons require terminal-notifier."
      printf '%s\n' "   Install with:  brew install terminal-notifier"
      ;;
    notify-send)
      printf '%s\n' "ℹ Basic notifications work, but interactive buttons require libnotify >= 0.7.9."
      printf '%s\n' "   Try:  sudo apt install libnotify-bin"
      ;;
    log-only)
      printf '%s\n' "⚠ No desktop notification backend available."
      printf '%s\n' "   Notifications will be appended to: $HEAP_SWEEPER_STATE_DIR/notifications.log"
      printf '%s\n' "   Optionally configure email fallback via 'heap-sweeper --config set notify_email you@example.com'"
      ;;
  esac

  printf '\nSending test notification...\n'
  hsweep_notify_send "heap-sweeper test" "If you can read this, notifications are working."
  printf 'Done.\n'
}
