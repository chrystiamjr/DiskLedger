#!/usr/bin/env bash
# tests/helpers.bash — shared setup for bats tests
#
# Each test runs in its own isolated $HEAP_SWEEPER_TEST_HOME so config/cache/state
# don't leak between tests or pollute the real user home.

setup_isolated_home() {
  HEAP_SWEEPER_TEST_HOME="$(mktemp -d -t heap-sweeper-tests.XXXXXX)"
  export HEAP_SWEEPER_TEST_HOME
  export HOME="$HEAP_SWEEPER_TEST_HOME"
  export XDG_CONFIG_HOME="$HEAP_SWEEPER_TEST_HOME/.config"
  export XDG_CACHE_HOME="$HEAP_SWEEPER_TEST_HOME/.cache"
  export XDG_STATE_HOME="$HEAP_SWEEPER_TEST_HOME/.local/state"
  mkdir -p "$XDG_CONFIG_HOME" "$XDG_CACHE_HOME" "$XDG_STATE_HOME"
}

teardown_isolated_home() {
  if [[ -n "${HEAP_SWEEPER_TEST_HOME:-}" && -d "$HEAP_SWEEPER_TEST_HOME" ]]; then
    rm -rf "$HEAP_SWEEPER_TEST_HOME"
  fi
}

source_libs() {
  local root
  root="$(cd "$BATS_TEST_DIRNAME/.." && pwd)"
  # shellcheck source=../lib/format.sh
  . "$root/lib/format.sh"
  # shellcheck source=../lib/config.sh
  . "$root/lib/config.sh"
  # shellcheck source=../lib/detect.sh
  . "$root/lib/detect.sh"
  # shellcheck source=../lib/scan.sh
  . "$root/lib/scan.sh"
}

make_hprof() {
  # Create a fake .hprof file of given size in MB at given path.
  local path="$1" size_mb="${2:-1}"
  mkdir -p "$(dirname "$path")"
  dd if=/dev/zero of="$path" bs=1048576 count="$size_mb" status=none
}

age_file() {
  # Set mtime to N days ago. Portable across BSD and GNU touch.
  local path="$1" days="$2"
  if touch -d "$days days ago" "$path" 2>/dev/null; then
    return 0
  fi
  # BSD touch (macOS) requires [[CC]YY]MMDDhhmm[.SS]
  local ts
  ts="$(date -v "-${days}d" +%Y%m%d%H%M 2>/dev/null || date -d "$days days ago" +%Y%m%d%H%M)"
  touch -t "$ts" "$path"
}
