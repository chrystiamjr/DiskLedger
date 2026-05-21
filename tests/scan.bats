#!/usr/bin/env bats
# tests/scan.bats — find + filter logic

load helpers

setup() {
  setup_isolated_home
  source_libs
  FIXTURE_DIR="$HEAP_SWEEPER_TEST_HOME/fixtures"
  mkdir -p "$FIXTURE_DIR"
  export HEAP_SWEEPER_SCAN_PATHS="$FIXTURE_DIR"
}

teardown() {
  teardown_isolated_home
}

@test "scan: finds .hprof file >= min_size and >= min_age" {
  make_hprof "$FIXTURE_DIR/java_error_in_phpstorm.hprof" 12
  age_file "$FIXTURE_DIR/java_error_in_phpstorm.hprof" 30
  hsweep_config_set min_age_days 7
  hsweep_config_set min_size_mb 10
  run hsweep_scan_run
  [ "$status" -eq 0 ]
  [[ "$output" == *"java_error_in_phpstorm.hprof"* ]]
  [[ "$output" == *"PhpStorm"* ]]
}

@test "scan: excludes files smaller than min_size_mb" {
  make_hprof "$FIXTURE_DIR/small.hprof" 1
  age_file "$FIXTURE_DIR/small.hprof" 30
  hsweep_config_set min_size_mb 10
  run hsweep_scan_run
  [ "$output" = "" ]
}

@test "scan: excludes files newer than min_age_days" {
  make_hprof "$FIXTURE_DIR/recent.hprof" 12
  # Fresh file (not aged).
  hsweep_config_set min_age_days 7
  hsweep_config_set min_size_mb 10
  run hsweep_scan_run
  [ "$output" = "" ]
}

@test "scan: TSV output has 4 tab-separated fields" {
  make_hprof "$FIXTURE_DIR/heapdump_eclipse.hprof" 12
  age_file "$FIXTURE_DIR/heapdump_eclipse.hprof" 30
  hsweep_config_set min_age_days 7
  hsweep_config_set min_size_mb 10
  run hsweep_scan_run
  [ "$status" -eq 0 ]
  # Count tabs in the first line.
  local first
  first="$(printf '%s\n' "$output" | head -n1)"
  local tab_count
  tab_count="$(printf '%s' "$first" | awk -F'\t' '{print NF-1}')"
  [ "$tab_count" -eq 3 ]
}

@test "scan: handles empty scan dirs gracefully" {
  hsweep_config_set min_size_mb 10
  run hsweep_scan_run
  [ "$status" -eq 0 ]
  [ "$output" = "" ]
}

@test "scan: total_size sums TSV first column" {
  printf '1000\tx\ty\tz\n2000\tx\ty\tz\n' | hsweep_scan_total_size > "$BATS_TMPDIR/sum"
  [ "$(cat "$BATS_TMPDIR/sum")" = "3000" ]
}

@test "scan: count sums TSV lines" {
  printf '1000\tx\ty\tz\n2000\tx\ty\tz\n' | hsweep_scan_count > "$BATS_TMPDIR/n"
  [ "$(cat "$BATS_TMPDIR/n")" = "2" ]
}

@test "scan: cache save + load round-trip" {
  printf '1000\t1700000000\tEclipse\t/tmp/heap.hprof\n' | hsweep_scan_save_cache >/dev/null
  run hsweep_scan_load_cache
  [[ "$output" == *"heap.hprof"* ]]
  hsweep_scan_clear_cache
  run hsweep_scan_load_cache
  [ "$output" = "" ]
}
