#!/usr/bin/env bash
# lib/format.sh — formatting + cross-platform stat/file helpers
#
# Source guard: only load once.
[[ -n "${_HEAP_SWEEPER_FORMAT_LOADED:-}" ]] && return 0
_HEAP_SWEEPER_FORMAT_LOADED=1

# Detected OS — set once at source time.
HEAP_SWEEPER_OS="$(uname -s)"
readonly HEAP_SWEEPER_OS

# Color support.
# Honors HEAP_SWEEPER_COLOR=auto|always|never (overrides config).
hsweep_init_colors() {
  local mode="${1:-auto}"
  local enable=0
  case "$mode" in
    always) enable=1 ;;
    never)  enable=0 ;;
    auto|*)
      if [[ -t 1 && "${TERM:-}" != "dumb" ]]; then
        enable=1
      fi
      ;;
  esac

  if (( enable )); then
    C_RESET=$'\033[0m'
    C_BOLD=$'\033[1m'
    C_DIM=$'\033[2m'
    C_RED=$'\033[31m'
    C_GREEN=$'\033[32m'
    C_YELLOW=$'\033[33m'
    C_BLUE=$'\033[34m'
    C_CYAN=$'\033[36m'
  else
    C_RESET= C_BOLD= C_DIM= C_RED= C_GREEN= C_YELLOW= C_BLUE= C_CYAN=
  fi
}

# Get file size in bytes, portable.
hsweep_file_size_bytes() {
  local path="$1"
  if [[ "$HEAP_SWEEPER_OS" == "Darwin" ]]; then
    stat -f '%z' "$path" 2>/dev/null
  else
    stat -c '%s' "$path" 2>/dev/null
  fi
}

# Get file mtime in epoch seconds, portable.
hsweep_file_mtime_epoch() {
  local path="$1"
  if [[ "$HEAP_SWEEPER_OS" == "Darwin" ]]; then
    stat -f '%m' "$path" 2>/dev/null
  else
    stat -c '%Y' "$path" 2>/dev/null
  fi
}

# Format bytes as human-readable (e.g., "2.1 GB").
# Pure bash arithmetic — no `bc`, no `awk`.
hsweep_format_size() {
  local bytes="${1:-0}"
  if [[ -z "$bytes" || "$bytes" == "0" ]]; then
    printf '0 B'
    return
  fi

  local units=("B" "KB" "MB" "GB" "TB")
  local i=0
  local size="$bytes"
  local remainder=0

  while (( size >= 1024 && i < 4 )); do
    remainder=$(( (size % 1024) * 10 / 1024 ))
    size=$(( size / 1024 ))
    i=$((i + 1))
  done

  if (( i == 0 )); then
    printf '%d %s' "$size" "${units[i]}"
  else
    printf '%d.%d %s' "$size" "$remainder" "${units[i]}"
  fi
}

# Format age (mtime epoch → human-readable like "15d", "3h", "2m").
hsweep_format_age() {
  local mtime="${1:-0}"
  local now
  now="$(date +%s)"
  local delta=$(( now - mtime ))

  if (( delta < 60 )); then
    printf '%ds' "$delta"
  elif (( delta < 3600 )); then
    printf '%dm' "$(( delta / 60 ))"
  elif (( delta < 86400 )); then
    printf '%dh' "$(( delta / 3600 ))"
  else
    printf '%dd' "$(( delta / 86400 ))"
  fi
}

# Calculate age in whole days from mtime epoch.
hsweep_age_days() {
  local mtime="${1:-0}"
  local now
  now="$(date +%s)"
  printf '%d' "$(( (now - mtime) / 86400 ))"
}

# Shorten a path for display: replace $HOME with ~.
hsweep_shorten_path() {
  local path="$1"
  printf '%s' "${path/#$HOME/~}"
}

# Truncate string to N chars, append … if cut.
hsweep_truncate() {
  local str="$1"
  local max="${2:-50}"
  if (( ${#str} > max )); then
    printf '%s…' "${str:0:max-1}"
  else
    printf '%s' "$str"
  fi
}

# ISO 8601 UTC timestamp for logs.
hsweep_iso_timestamp() {
  date -u +"%Y-%m-%dT%H:%M:%SZ"
}

# Print a horizontal rule of given width.
hsweep_hr() {
  local width="${1:-60}"
  printf '%*s\n' "$width" '' | tr ' ' '─'
}

# Log helpers (stderr, color-aware).
hsweep_log_info()  { printf '%s[info]%s %s\n'  "${C_BLUE:-}"   "${C_RESET:-}" "$*" >&2; }
hsweep_log_warn()  { printf '%s[warn]%s %s\n'  "${C_YELLOW:-}" "${C_RESET:-}" "$*" >&2; }
hsweep_log_error() { printf '%s[err]%s  %s\n'  "${C_RED:-}"    "${C_RESET:-}" "$*" >&2; }
hsweep_log_ok()    { printf '%s[ok]%s   %s\n'  "${C_GREEN:-}"  "${C_RESET:-}" "$*" >&2; }
