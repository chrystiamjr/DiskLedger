#!/usr/bin/env bash
# lib/config.sh — settings persistence (key=value)
#
# Config file: $XDG_CONFIG_HOME/heap-sweeper/config.conf
# Defaults to ~/.config/heap-sweeper/config.conf
#
# Source guard.
[[ -n "${_HEAP_SWEEPER_CONFIG_LOADED:-}" ]] && return 0
_HEAP_SWEEPER_CONFIG_LOADED=1

HEAP_SWEEPER_CONFIG_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/heap-sweeper"
HEAP_SWEEPER_CONFIG_FILE="$HEAP_SWEEPER_CONFIG_DIR/config.conf"
HEAP_SWEEPER_CACHE_DIR="${XDG_CACHE_HOME:-$HOME/.cache}/heap-sweeper"
HEAP_SWEEPER_STATE_DIR="${XDG_STATE_HOME:-$HOME/.local/state}/heap-sweeper"

# Defaults — single source of truth.
# Keep keys in sync with the Settings menu and ROADMAP.
hsweep_config_defaults() {
  cat <<'EOF'
scan_folders=$HOME:/tmp:/var/tmp
min_age_days=7
min_size_mb=10
excluded_patterns=node_modules,.git
app_detection=enabled
color_output=auto
log_retention_days=90
notification_mode=auto
notification_threshold_size_mb=1024
notification_threshold_count=3
notify_email=
schedule_enabled=false
schedule_interval_days=0
EOF
}

# Ensure directories exist.
hsweep_config_init_dirs() {
  mkdir -p "$HEAP_SWEEPER_CONFIG_DIR" "$HEAP_SWEEPER_CACHE_DIR" "$HEAP_SWEEPER_STATE_DIR"
}

# Write defaults if config doesn't exist.
hsweep_config_init() {
  hsweep_config_init_dirs
  if [[ ! -f "$HEAP_SWEEPER_CONFIG_FILE" ]]; then
    hsweep_config_defaults > "$HEAP_SWEEPER_CONFIG_FILE"
  fi
}

# Get a value by key. Returns default if not set in file.
hsweep_config_get() {
  local key="$1"
  hsweep_config_init

  # Try file first.
  local value
  value="$(awk -F= -v k="$key" '
    $1 == k { sub(/^[^=]*=/, ""); print; exit }
  ' "$HEAP_SWEEPER_CONFIG_FILE" 2>/dev/null)"

  if [[ -n "$value" ]]; then
    # Expand $HOME if literal in value.
    value="${value//\$HOME/$HOME}"
    printf '%s' "$value"
    return 0
  fi

  # Fall back to defaults.
  value="$(hsweep_config_defaults | awk -F= -v k="$key" '
    $1 == k { sub(/^[^=]*=/, ""); print; exit }
  ')"
  value="${value//\$HOME/$HOME}"
  printf '%s' "$value"
}

# Set a key=value. Creates or replaces the line.
hsweep_config_set() {
  local key="$1"
  local value="$2"
  hsweep_config_init

  local tmp
  tmp="$(mktemp -t heap-sweeper-conf.XXXXXX)"
  local found=0

  while IFS= read -r line || [[ -n "$line" ]]; do
    if [[ "$line" =~ ^${key}= ]]; then
      printf '%s=%s\n' "$key" "$value" >> "$tmp"
      found=1
    else
      printf '%s\n' "$line" >> "$tmp"
    fi
  done < "$HEAP_SWEEPER_CONFIG_FILE"

  if (( ! found )); then
    printf '%s=%s\n' "$key" "$value" >> "$tmp"
  fi

  mv "$tmp" "$HEAP_SWEEPER_CONFIG_FILE"
}

# Reset config to defaults (overwrites).
hsweep_config_reset() {
  hsweep_config_init_dirs
  hsweep_config_defaults > "$HEAP_SWEEPER_CONFIG_FILE"
}

# Dump all key=value pairs (for `--config get` with no key, or for debug).
hsweep_config_dump() {
  hsweep_config_init
  cat "$HEAP_SWEEPER_CONFIG_FILE"
}

# Get scan paths as a bash array via positional args.
# Usage: read -ra paths < <(hsweep_config_scan_paths)
hsweep_config_scan_paths() {
  # Allow env override.
  local raw="${HEAP_SWEEPER_SCAN_PATHS:-}"
  if [[ -z "$raw" ]]; then
    raw="$(hsweep_config_get scan_folders)"
  fi
  # Split on `:` or `,` (accept both for env var convenience).
  # Trailing newline via printf %s\n ensures the last entry is read by `while read`.
  printf '%s\n' "$raw" | tr ':,' '\n\n'
}
