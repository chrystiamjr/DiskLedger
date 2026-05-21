#!/usr/bin/env bash
# uninstall.sh — remove the heap-sweeper symlink.
#
# Does NOT delete config, cache, or state by default. Pass --purge to remove them too.
set -euo pipefail

TARGET_DIR="${INSTALL_PREFIX:-/usr/local/bin}"
BIN_DST="$TARGET_DIR/heap-sweeper"
PURGE=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --purge) PURGE=1 ; shift ;;
    *) printf 'Unknown arg: %s\n' "$1" >&2 ; exit 2 ;;
  esac
done

if [[ -L "$BIN_DST" || -f "$BIN_DST" ]]; then
  rm -f "$BIN_DST"
  printf 'Removed: %s\n' "$BIN_DST"
else
  printf 'Not installed at %s (nothing to remove)\n' "$BIN_DST"
fi

if (( PURGE )); then
  for d in \
    "${XDG_CONFIG_HOME:-$HOME/.config}/heap-sweeper" \
    "${XDG_CACHE_HOME:-$HOME/.cache}/heap-sweeper" \
    "${XDG_STATE_HOME:-$HOME/.local/state}/heap-sweeper"
  do
    if [[ -d "$d" ]]; then
      rm -rf "$d"
      printf 'Removed: %s\n' "$d"
    fi
  done

  # Best-effort schedule cleanup (silent if not enabled).
  if [[ -f "$HOME/Library/LaunchAgents/com.envolvosystems.heap-sweeper.plist" ]]; then
    launchctl unload "$HOME/Library/LaunchAgents/com.envolvosystems.heap-sweeper.plist" 2>/dev/null || true
    rm -f "$HOME/Library/LaunchAgents/com.envolvosystems.heap-sweeper.plist"
    printf 'Removed launchd plist\n'
  fi
fi
