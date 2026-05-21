#!/usr/bin/env bash
# lib/scan.sh — find .hprof files and emit TSV (size_bytes \t mtime_epoch \t app \t path)
#
# Honors:
#   - scan paths from config or HEAP_SWEEPER_SCAN_PATHS
#   - min_age_days, min_size_mb, excluded_patterns
#   - OS-specific exclusions (/System, /proc, /sys)
#
# Source guard.
[[ -n "${_HEAP_SWEEPER_SCAN_LOADED:-}" ]] && return 0
_HEAP_SWEEPER_SCAN_LOADED=1

# Build find prune args for excluded patterns.
_hsweep_scan_prune_args() {
  local args=()
  # OS-level exclusions
  if [[ "$HEAP_SWEEPER_OS" == "Darwin" ]]; then
    args+=( -path "/System" -prune -o -path "/private/var/db" -prune -o )
  else
    args+=( -path "/proc" -prune -o -path "/sys" -prune -o -path "/dev" -prune -o )
  fi

  # User-configured patterns (glob fragments).
  local raw
  raw="$(hsweep_config_get excluded_patterns 2>/dev/null || echo "")"
  if [[ -n "$raw" ]]; then
    local IFS=','
    # shellcheck disable=SC2206
    local patterns=( $raw )
    local p
    for p in "${patterns[@]}"; do
      [[ -z "$p" ]] && continue
      args+=( -path "*/$p" -prune -o -path "*/$p/*" -prune -o )
    done
  fi

  printf '%s\n' "${args[@]}"
}

# Run the scan. Writes TSV lines to stdout.
# Args (optional): override paths "p1 p2 p3"
hsweep_scan_run() {
  local override_paths="${1:-}"

  local min_age min_size_mb min_size_bytes
  min_age="$(hsweep_config_get min_age_days 2>/dev/null || echo 0)"
  min_size_mb="$(hsweep_config_get min_size_mb 2>/dev/null || echo 0)"
  min_size_bytes=$(( min_size_mb * 1024 * 1024 ))

  # Resolve paths to scan.
  local -a paths
  if [[ -n "$override_paths" ]]; then
    # shellcheck disable=SC2206
    paths=( $override_paths )
  else
    while IFS= read -r p; do
      [[ -n "$p" && -d "$p" && -r "$p" ]] && paths+=( "$p" )
    done < <(hsweep_config_scan_paths)
  fi

  if (( ${#paths[@]} == 0 )); then
    return 0
  fi

  # Build find command.
  local -a prune_args
  while IFS= read -r line; do
    prune_args+=( "$line" )
  done < <(_hsweep_scan_prune_args)

  # Use find with -print0 and -name "*.hprof" with mtime + size filters.
  # We do final filtering in bash to avoid GNU/BSD find differences in -size handling.
  local path
  for path in "${paths[@]}"; do
    # NB: We pass -mtime as a hint to reduce candidate set; final age check is in bash.
    local mtime_arg=()
    if [[ "$min_age" -gt 0 ]]; then
      mtime_arg=( -mtime "+$(( min_age - 1 ))" )
    fi

    # shellcheck disable=SC2086
    find "$path" "${prune_args[@]}" \
      -type f -name "*.hprof" "${mtime_arg[@]}" -print0 2>/dev/null
  done | while IFS= read -r -d '' file; do
    local size mtime age_days app
    size="$(hsweep_file_size_bytes "$file")"
    [[ -z "$size" ]] && continue
    if (( size < min_size_bytes )); then
      continue
    fi

    mtime="$(hsweep_file_mtime_epoch "$file")"
    [[ -z "$mtime" ]] && continue

    age_days="$(hsweep_age_days "$mtime")"
    if (( age_days < min_age )); then
      continue
    fi

    app="$(hsweep_detect_app "$file")"
    printf '%s\t%s\t%s\t%s\n' "$size" "$mtime" "$app" "$file"
  done
}

# Save TSV to cache.
hsweep_scan_save_cache() {
  hsweep_config_init_dirs
  local cache="$HEAP_SWEEPER_CACHE_DIR/last-scan.tsv"
  cat > "$cache"
  printf '%s\n' "$cache"
}

# Load TSV from cache (stdout). Empty if no cache.
hsweep_scan_load_cache() {
  local cache="$HEAP_SWEEPER_CACHE_DIR/last-scan.tsv"
  if [[ -f "$cache" ]]; then
    cat "$cache"
  fi
}

# Clear cache.
hsweep_scan_clear_cache() {
  rm -f "$HEAP_SWEEPER_CACHE_DIR/last-scan.tsv"
}

# Sum total size in bytes from TSV on stdin.
hsweep_scan_total_size() {
  awk -F'\t' '{ sum += $1 } END { print sum+0 }'
}

# Count rows from TSV on stdin.
hsweep_scan_count() {
  awk 'END { print NR+0 }'
}
