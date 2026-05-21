#!/usr/bin/env bats
# tests/config.bats — config get/set/reset round-trip

load helpers

setup() {
  setup_isolated_home
  source_libs
}

teardown() {
  teardown_isolated_home
}

@test "config: defaults written on first init" {
  hsweep_config_init
  [ -f "$XDG_CONFIG_HOME/heap-sweeper/config.conf" ]
}

@test "config: get returns default when key not set" {
  run hsweep_config_get min_age_days
  [ "$status" -eq 0 ]
  [ "$output" = "7" ]
}

@test "config: set + get round-trip" {
  hsweep_config_set min_age_days 14
  run hsweep_config_get min_age_days
  [ "$output" = "14" ]
}

@test "config: set creates key if absent" {
  hsweep_config_set notify_email "user@example.com"
  run hsweep_config_get notify_email
  [ "$output" = "user@example.com" ]
}

@test "config: reset restores defaults" {
  hsweep_config_set min_age_days 999
  hsweep_config_reset
  run hsweep_config_get min_age_days
  [ "$output" = "7" ]
}

@test "config: scan_folders expands \$HOME" {
  run hsweep_config_get scan_folders
  [[ "$output" == "$HOME"* ]]
}

@test "config: dump prints full file" {
  hsweep_config_init
  run hsweep_config_dump
  [ "$status" -eq 0 ]
  [[ "$output" == *"min_age_days"* ]]
  [[ "$output" == *"scan_folders"* ]]
}
