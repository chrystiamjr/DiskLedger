#!/usr/bin/env bash
# lib/tui.sh — interactive TUI: menus, selection, prompts
#
# Source guard.
[[ -n "${_HEAP_SWEEPER_TUI_LOADED:-}" ]] && return 0
_HEAP_SWEEPER_TUI_LOADED=1

HEAP_SWEEPER_VERSION="1.0.0"

# ───── selection-table state ──────────────────────────────────────
# Parallel arrays (bash 3.2 compatible — no associative arrays):
#   _HSWEEP_SIZE[i] _HSWEEP_MTIME[i] _HSWEEP_APP[i] _HSWEEP_PATH[i] _HSWEEP_SELECTED[i]
_HSWEEP_SIZE=()
_HSWEEP_MTIME=()
_HSWEEP_APP=()
_HSWEEP_PATH=()
_HSWEEP_SELECTED=()

_hsweep_tui_load_tsv() {
  _HSWEEP_SIZE=() _HSWEEP_MTIME=() _HSWEEP_APP=() _HSWEEP_PATH=() _HSWEEP_SELECTED=()
  local line
  while IFS=$'\t' read -r size mtime app path; do
    [[ -z "$path" ]] && continue
    _HSWEEP_SIZE+=("$size")
    _HSWEEP_MTIME+=("$mtime")
    _HSWEEP_APP+=("$app")
    _HSWEEP_PATH+=("$path")
    _HSWEEP_SELECTED+=(0)
  done
}

_hsweep_tui_total_size() {
  local sum=0 i
  for i in "${!_HSWEEP_SIZE[@]}"; do
    sum=$(( sum + _HSWEEP_SIZE[i] ))
  done
  echo "$sum"
}

_hsweep_tui_selected_count() {
  local n=0 i
  for i in "${!_HSWEEP_SELECTED[@]}"; do
    (( _HSWEEP_SELECTED[i] == 1 )) && n=$(( n + 1 ))
  done
  echo "$n"
}

_hsweep_tui_selected_size() {
  local sum=0 i
  for i in "${!_HSWEEP_SELECTED[@]}"; do
    (( _HSWEEP_SELECTED[i] == 1 )) && sum=$(( sum + _HSWEEP_SIZE[i] ))
  done
  echo "$sum"
}

_hsweep_tui_render_table() {
  local total_count="${#_HSWEEP_PATH[@]}"
  local total_size
  total_size="$(_hsweep_tui_total_size)"
  local sel_count
  sel_count="$(_hsweep_tui_selected_count)"
  local sel_size
  sel_size="$(_hsweep_tui_selected_size)"

  printf '\n%sFound %d files · %s total · %s%d selected · %s%s\n\n' \
    "${C_BOLD:-}" "$total_count" "$(hsweep_format_size "$total_size")" \
    "${C_GREEN:-}" "$sel_count" "$(hsweep_format_size "$sel_size")" "${C_RESET:-}"

  printf '  %-4s %-3s %-10s %-6s %-18s %s\n' '#' 'SEL' 'SIZE' 'AGE' 'APP' 'PATH'
  hsweep_hr 78

  local i mark path_short app_trunc
  for i in "${!_HSWEEP_PATH[@]}"; do
    if (( _HSWEEP_SELECTED[i] == 1 )); then
      mark="[x]"
    else
      mark="[ ]"
    fi
    path_short="$(hsweep_shorten_path "${_HSWEEP_PATH[i]}")"
    path_short="$(hsweep_truncate "$path_short" 40)"
    app_trunc="$(hsweep_truncate "${_HSWEEP_APP[i]}" 18)"
    printf '  %-4s %-3s %-10s %-6s %-18s %s\n' \
      "$(( i + 1 ))" \
      "$mark" \
      "$(hsweep_format_size "${_HSWEEP_SIZE[i]}")" \
      "$(hsweep_format_age "${_HSWEEP_MTIME[i]}")" \
      "$app_trunc" \
      "$path_short"
  done
}

_hsweep_tui_print_commands() {
  cat <<'EOF'

Commands:
  <num>      toggle selection for row #num
  a          select all
  n          deselect all
  o <days>   select all older than <days>
  d          delete selected
  q          quit without deleting
EOF
}

_hsweep_tui_mark_older_than() {
  local days="$1"
  local now i age_days
  now="$(date +%s)"
  for i in "${!_HSWEEP_MTIME[@]}"; do
    age_days=$(( (now - _HSWEEP_MTIME[i]) / 86400 ))
    if (( age_days >= days )); then
      _HSWEEP_SELECTED[i]=1
    fi
  done
}

# Append a deletion to today's audit log.
_hsweep_tui_log_delete() {
  local path="$1" size="$2" app="$3"
  hsweep_config_init_dirs
  local logf
  logf="$HEAP_SWEEPER_STATE_DIR/cleanup-$(date +%Y-%m-%d).log"
  printf '%s DELETE %s %s %s\n' "$(hsweep_iso_timestamp)" "$path" "$size" "$app" >> "$logf"
}

_hsweep_tui_perform_delete() {
  local removed=0
  local freed=0
  local i path
  for i in "${!_HSWEEP_SELECTED[@]}"; do
    (( _HSWEEP_SELECTED[i] == 1 )) || continue
    path="${_HSWEEP_PATH[i]}"
    if rm -f -- "$path" 2>/dev/null; then
      _hsweep_tui_log_delete "$path" "${_HSWEEP_SIZE[i]}" "${_HSWEEP_APP[i]}"
      removed=$(( removed + 1 ))
      freed=$(( freed + _HSWEEP_SIZE[i] ))
    else
      hsweep_log_warn "Failed to remove: $path"
    fi
  done
  hsweep_log_ok "Removed $removed file(s); freed $(hsweep_format_size "$freed")."
  # Invalidate cache so a subsequent --review doesn't show ghosts.
  hsweep_scan_clear_cache
}

# Interactive review of the file list. Operates on whatever _HSWEEP_* arrays are populated.
hsweep_tui_review_loop() {
  if (( ${#_HSWEEP_PATH[@]} == 0 )); then
    hsweep_log_info "No matching .hprof files."
    return 0
  fi

  while true; do
    _hsweep_tui_render_table
    _hsweep_tui_print_commands
    printf '\n> '
    local input
    IFS= read -r input || break

    case "$input" in
      ''|q|Q)
        return 0
        ;;
      a|A)
        local i
        for i in "${!_HSWEEP_SELECTED[@]}"; do _HSWEEP_SELECTED[i]=1; done
        ;;
      n|N)
        local i
        for i in "${!_HSWEEP_SELECTED[@]}"; do _HSWEEP_SELECTED[i]=0; done
        ;;
      o\ *)
        local days="${input#o }"
        if [[ "$days" =~ ^[0-9]+$ ]]; then
          _hsweep_tui_mark_older_than "$days"
        else
          hsweep_log_warn "Usage: o <days>"
        fi
        ;;
      d|D)
        local sel_count
        sel_count="$(_hsweep_tui_selected_count)"
        if (( sel_count == 0 )); then
          hsweep_log_warn "Nothing selected."
          continue
        fi
        local sel_size
        sel_size="$(_hsweep_tui_selected_size)"
        printf 'Delete %d file(s) (%s)? [y/N]: ' "$sel_count" "$(hsweep_format_size "$sel_size")"
        local confirm
        IFS= read -r confirm || confirm=""
        if [[ "$confirm" == "y" || "$confirm" == "Y" ]]; then
          _hsweep_tui_perform_delete
          return 0
        fi
        ;;
      [0-9]*)
        local idx=$(( input - 1 ))
        if (( idx >= 0 && idx < ${#_HSWEEP_PATH[@]} )); then
          if (( _HSWEEP_SELECTED[idx] == 1 )); then
            _HSWEEP_SELECTED[idx]=0
          else
            _HSWEEP_SELECTED[idx]=1
          fi
        else
          hsweep_log_warn "Index out of range: $input"
        fi
        ;;
      *)
        hsweep_log_warn "Unknown command: $input"
        ;;
    esac
  done
}

# ───── menus ──────────────────────────────────────────────────────

_hsweep_tui_pause() {
  printf '\nPress ENTER to continue...'
  IFS= read -r _ || true
}

hsweep_tui_settings_menu() {
  while true; do
    clear 2>/dev/null || true
    local sf min_age min_size excluded app_det color logr
    sf="$(hsweep_config_get scan_folders)"
    min_age="$(hsweep_config_get min_age_days)"
    min_size="$(hsweep_config_get min_size_mb)"
    excluded="$(hsweep_config_get excluded_patterns)"
    app_det="$(hsweep_config_get app_detection)"
    color="$(hsweep_config_get color_output)"
    logr="$(hsweep_config_get log_retention_days)"
    local sf_count
    sf_count="$(printf '%s' "$sf" | tr ':' '\n' | grep -c .)"

    cat <<EOF
${C_BOLD}Settings${C_RESET}

  1) Scan folders          ($sf_count configured)
  2) Minimum file age      ($min_age days)
  3) Minimum file size     ($min_size MB)
  4) Excluded patterns     ($excluded)
  5) Auto-detect apps      ($app_det)
  6) Color output          ($color)
  7) Log retention         ($logr days)
  8) Notifications         (submenu)
  9) Reset to defaults
  0) Back
EOF
    printf '\n> '
    local choice
    IFS= read -r choice || return 0
    case "$choice" in
      1) hsweep_tui_scan_folders_menu ;;
      2) _hsweep_tui_prompt_set min_age_days "Minimum file age (days, integer): " "^[0-9]+$" ;;
      3) _hsweep_tui_prompt_set min_size_mb  "Minimum file size (MB, integer): " "^[0-9]+$" ;;
      4) _hsweep_tui_prompt_set excluded_patterns "Excluded patterns (comma-separated): " ".*" ;;
      5)
        local cur next
        cur="$(hsweep_config_get app_detection)"
        if [[ "$cur" == "enabled" ]]; then next=disabled; else next=enabled; fi
        hsweep_config_set app_detection "$next"
        ;;
      6) _hsweep_tui_prompt_choice color_output "Color output [auto/always/never]: " "auto always never" ;;
      7) _hsweep_tui_prompt_set log_retention_days "Log retention (days): " "^[0-9]+$" ;;
      8) hsweep_tui_notifications_menu ;;
      9) hsweep_config_reset; hsweep_log_ok "Config reset to defaults." ; _hsweep_tui_pause ;;
      0|q|Q|"") return 0 ;;
      *) hsweep_log_warn "Invalid choice." ; _hsweep_tui_pause ;;
    esac
  done
}

_hsweep_tui_prompt_set() {
  local key="$1" prompt="$2" regex="$3"
  printf '%s' "$prompt"
  local value
  IFS= read -r value || return 0
  if [[ -z "$value" ]]; then return 0; fi
  if [[ "$value" =~ $regex ]]; then
    hsweep_config_set "$key" "$value"
    hsweep_log_ok "$key = $value"
  else
    hsweep_log_warn "Invalid value (must match: $regex)"
  fi
  _hsweep_tui_pause
}

_hsweep_tui_prompt_choice() {
  local key="$1" prompt="$2" choices="$3"
  printf '%s' "$prompt"
  local value
  IFS= read -r value || return 0
  [[ -z "$value" ]] && return 0
  local c found=0
  for c in $choices; do
    [[ "$c" == "$value" ]] && found=1 && break
  done
  if (( found )); then
    hsweep_config_set "$key" "$value"
    hsweep_log_ok "$key = $value"
  else
    hsweep_log_warn "Invalid choice. Allowed: $choices"
  fi
  _hsweep_tui_pause
}

hsweep_tui_scan_folders_menu() {
  while true; do
    clear 2>/dev/null || true
    local raw
    raw="$(hsweep_config_get scan_folders)"
    local -a paths
    local IFS=':'
    # shellcheck disable=SC2206
    paths=( $raw )
    unset IFS

    cat <<EOF
${C_BOLD}Scan folders${C_RESET}

Currently configured:
EOF
    local i
    if (( ${#paths[@]} == 0 )); then
      printf '  (none)\n'
    else
      for i in "${!paths[@]}"; do
        printf '  [%d] %s\n' "$(( i + 1 ))" "${paths[i]}"
      done
    fi

    cat <<'EOF'

  a) Add new path
  r <N>) Remove path #N
  0) Back
EOF
    printf '\n> '
    local choice
    IFS= read -r choice || return 0
    case "$choice" in
      a|A)
        printf 'New path: '
        local newp
        IFS= read -r newp || continue
        if [[ -z "$newp" ]]; then continue; fi
        if [[ ! -d "$newp" ]]; then
          hsweep_log_warn "Not a directory: $newp"
          _hsweep_tui_pause
          continue
        fi
        if [[ ! -r "$newp" ]]; then
          hsweep_log_warn "Not readable: $newp"
          _hsweep_tui_pause
          continue
        fi
        paths+=( "$newp" )
        local joined
        joined="$(IFS=':'; echo "${paths[*]}")"
        hsweep_config_set scan_folders "$joined"
        ;;
      r\ *|R\ *)
        local idx="${choice#? }"
        if [[ "$idx" =~ ^[0-9]+$ ]]; then
          idx=$(( idx - 1 ))
          if (( idx >= 0 && idx < ${#paths[@]} )); then
            local -a new_paths
            local j
            for j in "${!paths[@]}"; do
              (( j != idx )) && new_paths+=( "${paths[j]}" )
            done
            local joined
            joined="$(IFS=':'; echo "${new_paths[*]}")"
            hsweep_config_set scan_folders "$joined"
          fi
        fi
        ;;
      0|q|Q|"") return 0 ;;
      *) hsweep_log_warn "Invalid choice." ; _hsweep_tui_pause ;;
    esac
  done
}

hsweep_tui_notifications_menu() {
  while true; do
    clear 2>/dev/null || true
    local backend mode tcount tsize email
    backend="$(hsweep_notify_detect_backend)"
    mode="$(hsweep_config_get notification_mode)"
    tcount="$(hsweep_config_get notification_threshold_count)"
    tsize="$(hsweep_config_get notification_threshold_size_mb)"
    email="$(hsweep_config_get notify_email)"
    [[ -z "$email" ]] && email="(not configured)"

    cat <<EOF
${C_BOLD}Notifications${C_RESET}

  Backend detected: $backend

  1) Mode                ($mode)
  2) Threshold count     ($tcount files)
  3) Threshold size      ($tsize MB)
  4) Email fallback      ($email)
  5) Test notification
  0) Back
EOF
    printf '\n> '
    local choice
    IFS= read -r choice || return 0
    case "$choice" in
      1) _hsweep_tui_prompt_choice notification_mode "Mode [auto/informative/silent/disabled]: " "auto informative silent disabled" ;;
      2) _hsweep_tui_prompt_set notification_threshold_count "Threshold count: " "^[0-9]+$" ;;
      3) _hsweep_tui_prompt_set notification_threshold_size_mb "Threshold size (MB): " "^[0-9]+$" ;;
      4) _hsweep_tui_prompt_set notify_email "Email address (blank to disable): " ".*" ;;
      5) hsweep_notify_send "heap-sweeper test" "If you can read this, notifications work." ; hsweep_log_ok "Sent." ; _hsweep_tui_pause ;;
      0|q|Q|"") return 0 ;;
      *) hsweep_log_warn "Invalid choice." ; _hsweep_tui_pause ;;
    esac
  done
}

hsweep_tui_schedule_menu() {
  while true; do
    clear 2>/dev/null || true
    printf '%sSchedule auto-run%s\n\n' "${C_BOLD:-}" "${C_RESET:-}"
    hsweep_schedule_status
    cat <<'EOF'

  1) Enable — every 7 days
  2) Enable — every 14 days
  3) Enable — every 30 days
  4) Enable — custom interval
  5) Disable
  0) Back
EOF
    printf '\n> '
    local choice
    IFS= read -r choice || return 0
    case "$choice" in
      1) hsweep_schedule_enable 7 ;  _hsweep_tui_pause ;;
      2) hsweep_schedule_enable 14 ; _hsweep_tui_pause ;;
      3) hsweep_schedule_enable 30 ; _hsweep_tui_pause ;;
      4)
        printf 'Custom interval (days): '
        local days
        IFS= read -r days || continue
        if [[ "$days" =~ ^[0-9]+$ ]]; then
          hsweep_schedule_enable "$days"
        else
          hsweep_log_warn "Must be an integer."
        fi
        _hsweep_tui_pause
        ;;
      5) hsweep_schedule_disable ; _hsweep_tui_pause ;;
      0|q|Q|"") return 0 ;;
      *) hsweep_log_warn "Invalid choice." ; _hsweep_tui_pause ;;
    esac
  done
}

hsweep_tui_main_menu() {
  while true; do
    clear 2>/dev/null || true
    cat <<EOF
${C_BOLD}heap-sweeper v${HEAP_SWEEPER_VERSION}${C_RESET}

  1) Scan (use configured folders)
  2) Scan custom path
  3) Review last cached scan
  4) Settings
  5) Schedule auto-run
  6) Setup notifications
  7) Help
  0) Quit
EOF
    printf '\n> '
    local choice
    IFS= read -r choice || return 0
    case "$choice" in
      1) hsweep_tui_run_scan ;;
      2) hsweep_tui_run_scan_custom ;;
      3) hsweep_tui_review_cache ;;
      4) hsweep_tui_settings_menu ;;
      5) hsweep_tui_schedule_menu ;;
      6) hsweep_notify_setup ; _hsweep_tui_pause ;;
      7) hsweep_tui_help ;;
      0|q|Q|"") return 0 ;;
      *) hsweep_log_warn "Invalid choice." ; _hsweep_tui_pause ;;
    esac
  done
}

hsweep_tui_run_scan() {
  printf 'Scanning...\n'
  local tsv
  tsv="$(hsweep_scan_run)"
  printf '%s\n' "$tsv" | _hsweep_tui_load_tsv
  hsweep_tui_review_loop
  _hsweep_tui_pause
}

hsweep_tui_run_scan_custom() {
  printf 'Path(s) to scan (space-separated): '
  local paths
  IFS= read -r paths || return 0
  [[ -z "$paths" ]] && return 0
  printf 'Scanning...\n'
  local tsv
  tsv="$(hsweep_scan_run "$paths")"
  printf '%s\n' "$tsv" | _hsweep_tui_load_tsv
  hsweep_tui_review_loop
  _hsweep_tui_pause
}

hsweep_tui_review_cache() {
  local tsv
  tsv="$(hsweep_scan_load_cache)"
  if [[ -z "$tsv" ]]; then
    hsweep_log_warn "No cached scan found. Run a scan first."
    _hsweep_tui_pause
    return 0
  fi
  printf '%s\n' "$tsv" | _hsweep_tui_load_tsv
  hsweep_tui_review_loop
  _hsweep_tui_pause
}

hsweep_tui_help() {
  cat <<'EOF'
heap-sweeper — find and clean JVM heap dumps (.hprof) safely.

Workflow:
  1. Run a scan. The tool finds .hprof files in your configured paths
     and shows them in a table.
  2. Review the table. Toggle selections by row number, or use bulk
     commands (a / n / o <days>).
  3. Press 'd' to delete selected files. Confirms once before deleting.

Scheduling:
  Enable an auto-scan in the Schedule menu. The scheduled job runs in
  the background, caches results, and sends a desktop notification
  when files cross your configured thresholds. Click "Clean now" on
  the notification (or run 'heap-sweeper --review') to act on it.

Config lives in: $HOME/.config/heap-sweeper/config.conf
Logs live in:    $HOME/.local/state/heap-sweeper/
Cache lives in:  $HOME/.cache/heap-sweeper/
EOF
  _hsweep_tui_pause
}
