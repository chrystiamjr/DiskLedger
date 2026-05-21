#!/usr/bin/env bash
# lib/schedule.sh — enable/disable scheduled scans across platforms
#
# Backend detection order: launchd (macOS) → systemd user timer → crontab fallback.
#
# Source guard.
[[ -n "${_HEAP_SWEEPER_SCHEDULE_LOADED:-}" ]] && return 0
_HEAP_SWEEPER_SCHEDULE_LOADED=1

HEAP_SWEEPER_LAUNCHD_LABEL="com.envolvosystems.heap-sweeper"
HEAP_SWEEPER_SYSTEMD_UNIT="heap-sweeper"
HEAP_SWEEPER_CRON_MARKER="# heap-sweeper-managed"

# Path of installed binary (resolves symlinks).
_hsweep_schedule_bin_path() {
  local bin
  bin="$(command -v heap-sweeper 2>/dev/null || echo "")"
  if [[ -z "$bin" ]]; then
    # Fall back to the source repo bin (relative to this lib).
    local lib_dir
    lib_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
    bin="$lib_dir/../bin/heap-sweeper"
  fi
  printf '%s' "$bin"
}

hsweep_schedule_detect_backend() {
  case "$HEAP_SWEEPER_OS" in
    Darwin)
      command -v launchctl >/dev/null 2>&1 && { echo "launchd"; return; }
      ;;
    Linux)
      if command -v systemctl >/dev/null 2>&1 && systemctl --user --version >/dev/null 2>&1; then
        echo "systemd"; return
      fi
      ;;
  esac
  if command -v crontab >/dev/null 2>&1; then
    echo "cron"; return
  fi
  echo "none"
}

# Substitute template placeholders.
# Args: template_path output_path k1 v1 k2 v2 ...
_hsweep_schedule_render() {
  local tpl="$1" out="$2"
  shift 2
  local content
  content="$(cat "$tpl")"
  while (( $# >= 2 )); do
    local key="$1" value="$2"
    shift 2
    # Escape `/` and `&` for sed replacement.
    local escaped
    escaped="${value//\\/\\\\}"
    escaped="${escaped//&/\\&}"
    escaped="${escaped//|/\\|}"
    content="$(printf '%s' "$content" | sed "s|$key|$escaped|g")"
  done
  printf '%s\n' "$content" > "$out"
}

_hsweep_schedule_share_dir() {
  local lib_dir
  lib_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
  printf '%s/../share' "$lib_dir"
}

# ───── launchd (macOS) ────────────────────────────────────────────

_hsweep_schedule_launchd_plist_path() {
  printf '%s/Library/LaunchAgents/%s.plist' "$HOME" "$HEAP_SWEEPER_LAUNCHD_LABEL"
}

_hsweep_schedule_launchd_enable() {
  local days="$1"
  local interval=$(( days * 24 * 60 * 60 ))
  local plist
  plist="$(_hsweep_schedule_launchd_plist_path)"
  mkdir -p "$(dirname "$plist")"
  hsweep_config_init_dirs
  local logf="$HEAP_SWEEPER_STATE_DIR/scheduled.log"

  _hsweep_schedule_render \
    "$(_hsweep_schedule_share_dir)/launchd.plist.template" \
    "$plist" \
    __LABEL__ "$HEAP_SWEEPER_LAUNCHD_LABEL" \
    __BIN__ "$(_hsweep_schedule_bin_path)" \
    __INTERVAL_SECONDS__ "$interval" \
    __LOG__ "$logf"

  # Reload if already loaded.
  launchctl unload "$plist" >/dev/null 2>&1 || true
  launchctl load "$plist"
}

_hsweep_schedule_launchd_disable() {
  local plist
  plist="$(_hsweep_schedule_launchd_plist_path)"
  if [[ -f "$plist" ]]; then
    launchctl unload "$plist" >/dev/null 2>&1 || true
    rm -f "$plist"
  fi
}

_hsweep_schedule_launchd_status() {
  if launchctl list 2>/dev/null | grep -q "$HEAP_SWEEPER_LAUNCHD_LABEL"; then
    echo "enabled"
  else
    echo "disabled"
  fi
}

# ───── systemd user timer (Linux) ─────────────────────────────────

_hsweep_schedule_systemd_dir() {
  printf '%s/.config/systemd/user' "$HOME"
}

_hsweep_schedule_systemd_enable() {
  local days="$1"
  local dir
  dir="$(_hsweep_schedule_systemd_dir)"
  mkdir -p "$dir"
  hsweep_config_init_dirs
  local logf="$HEAP_SWEEPER_STATE_DIR/scheduled.log"

  _hsweep_schedule_render \
    "$(_hsweep_schedule_share_dir)/systemd.service.template" \
    "$dir/$HEAP_SWEEPER_SYSTEMD_UNIT.service" \
    __BIN__ "$(_hsweep_schedule_bin_path)" \
    __LOG__ "$logf"

  _hsweep_schedule_render \
    "$(_hsweep_schedule_share_dir)/systemd.timer.template" \
    "$dir/$HEAP_SWEEPER_SYSTEMD_UNIT.timer" \
    __INTERVAL_DAYS__ "$days"

  systemctl --user daemon-reload
  systemctl --user enable --now "$HEAP_SWEEPER_SYSTEMD_UNIT.timer"
}

_hsweep_schedule_systemd_disable() {
  systemctl --user disable --now "$HEAP_SWEEPER_SYSTEMD_UNIT.timer" >/dev/null 2>&1 || true
  local dir
  dir="$(_hsweep_schedule_systemd_dir)"
  rm -f "$dir/$HEAP_SWEEPER_SYSTEMD_UNIT.timer" "$dir/$HEAP_SWEEPER_SYSTEMD_UNIT.service"
  systemctl --user daemon-reload >/dev/null 2>&1 || true
}

_hsweep_schedule_systemd_status() {
  if systemctl --user is-enabled "$HEAP_SWEEPER_SYSTEMD_UNIT.timer" >/dev/null 2>&1; then
    echo "enabled"
  else
    echo "disabled"
  fi
}

# ───── crontab fallback ───────────────────────────────────────────

_hsweep_schedule_cron_enable() {
  local days="$1"
  local bin
  bin="$(_hsweep_schedule_bin_path)"
  # Run at 03:00 every N days. We approximate by computing day-of-month=*/N.
  local cron_line
  cron_line="0 3 */$days * * $bin --scheduled-scan $HEAP_SWEEPER_CRON_MARKER"

  # Remove existing line then re-add.
  local current
  current="$(crontab -l 2>/dev/null || echo "")"
  local filtered
  filtered="$(printf '%s\n' "$current" | grep -v "$HEAP_SWEEPER_CRON_MARKER" || true)"
  { printf '%s\n' "$filtered"; printf '%s\n' "$cron_line"; } | crontab -
}

_hsweep_schedule_cron_disable() {
  local current
  current="$(crontab -l 2>/dev/null || echo "")"
  printf '%s\n' "$current" | grep -v "$HEAP_SWEEPER_CRON_MARKER" | crontab -
}

_hsweep_schedule_cron_status() {
  if crontab -l 2>/dev/null | grep -q "$HEAP_SWEEPER_CRON_MARKER"; then
    echo "enabled"
  else
    echo "disabled"
  fi
}

# ───── Public dispatch ────────────────────────────────────────────

# Enable schedule. Arg: days (integer >= 1).
hsweep_schedule_enable() {
  local days="${1:-7}"
  if ! [[ "$days" =~ ^[0-9]+$ ]] || (( days < 1 )); then
    hsweep_log_error "Schedule interval must be a positive integer (days)."
    return 1
  fi

  local backend
  backend="$(hsweep_schedule_detect_backend)"
  case "$backend" in
    launchd) _hsweep_schedule_launchd_enable "$days" ;;
    systemd) _hsweep_schedule_systemd_enable "$days" ;;
    cron)    _hsweep_schedule_cron_enable "$days" ;;
    none)
      hsweep_log_error "No supported scheduler found (launchd / systemd --user / cron)."
      return 1
      ;;
  esac

  hsweep_config_set schedule_enabled true
  hsweep_config_set schedule_interval_days "$days"
  hsweep_log_ok "Scheduled scan enabled: every $days day(s) via $backend."
}

hsweep_schedule_disable() {
  local backend
  backend="$(hsweep_schedule_detect_backend)"
  case "$backend" in
    launchd) _hsweep_schedule_launchd_disable ;;
    systemd) _hsweep_schedule_systemd_disable ;;
    cron)    _hsweep_schedule_cron_disable ;;
  esac
  hsweep_config_set schedule_enabled false
  hsweep_config_set schedule_interval_days 0
  hsweep_log_ok "Scheduled scan disabled."
}

hsweep_schedule_status() {
  local backend
  backend="$(hsweep_schedule_detect_backend)"
  local state="disabled"
  case "$backend" in
    launchd) state="$(_hsweep_schedule_launchd_status)" ;;
    systemd) state="$(_hsweep_schedule_systemd_status)" ;;
    cron)    state="$(_hsweep_schedule_cron_status)" ;;
  esac
  local days
  days="$(hsweep_config_get schedule_interval_days 2>/dev/null || echo 0)"
  printf 'Backend: %s\nStatus: %s\nInterval: %s day(s)\n' "$backend" "$state" "$days"
}
