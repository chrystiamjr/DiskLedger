#!/usr/bin/env bats
# tests/detect.bats — app-origin detection

load helpers

setup() {
  setup_isolated_home
  source_libs
}

teardown() {
  teardown_isolated_home
}

@test "detect: PhpStorm filename" {
  run hsweep_detect_app /tmp/java_error_in_phpstorm.hprof
  [ "$status" -eq 0 ]
  [ "$output" = "PhpStorm" ]
}

@test "detect: IntelliJ filename" {
  run hsweep_detect_app /tmp/java_error_in_idea.hprof
  [ "$status" -eq 0 ]
  [ "$output" = "IntelliJ IDEA" ]
}

@test "detect: WebStorm filename" {
  run hsweep_detect_app /tmp/java_error_in_webstorm.hprof
  [ "$output" = "WebStorm" ]
}

@test "detect: Android Studio filename" {
  run hsweep_detect_app /tmp/java_error_in_studio.hprof
  [ "$output" = "Android Studio" ]
}

@test "detect: Eclipse heapdump filename" {
  run hsweep_detect_app /tmp/heapdump_20260521.hprof
  [ "$output" = "Eclipse" ]
}

@test "detect: JVM jmap pattern" {
  run hsweep_detect_app /tmp/java_pid1234.hprof
  [ "$output" = "JVM (jmap)" ]
}

@test "detect: Gradle path heuristic" {
  run hsweep_detect_app "$HOME/.gradle/daemon/heap.hprof"
  [ "$output" = "Gradle daemon" ]
}

@test "detect: Maven path heuristic" {
  run hsweep_detect_app "$HOME/.m2/repository/heap.hprof"
  [ "$output" = "Maven" ]
}

@test "detect: JetBrains path heuristic" {
  run hsweep_detect_app "$HOME/Library/Logs/JetBrains/PhpStorm/heap.hprof"
  [ "$output" = "JetBrains" ]
}

@test "detect: Unknown when no match" {
  run hsweep_detect_app /tmp/random.hprof
  [ "$output" = "Unknown" ]
}

@test "detect: disabled when app_detection=disabled" {
  hsweep_config_set app_detection disabled
  run hsweep_detect_app /tmp/java_error_in_phpstorm.hprof
  [ "$output" = "—" ]
}
