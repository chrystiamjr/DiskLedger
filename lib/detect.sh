#!/usr/bin/env bash
# lib/detect.sh — guess which app produced a .hprof file
# Two layers: filename regex, then parent-path heuristic.
#
# Returns app name on stdout, "Unknown" if no match.
#
# Source guard.
[[ -n "${_HEAP_SWEEPER_DETECT_LOADED:-}" ]] && return 0
_HEAP_SWEEPER_DETECT_LOADED=1

# Layer 1: filename → app.
# Order matters — more specific patterns first.
_hsweep_detect_by_filename() {
  local name="$1"
  case "$name" in
    java_error_in_phpstorm*)   echo "PhpStorm" ;;
    java_error_in_webstorm*)   echo "WebStorm" ;;
    java_error_in_idea*)       echo "IntelliJ IDEA" ;;
    java_error_in_intellij*)   echo "IntelliJ IDEA" ;;
    java_error_in_pycharm*)    echo "PyCharm" ;;
    java_error_in_rider*)      echo "Rider" ;;
    java_error_in_goland*)     echo "GoLand" ;;
    java_error_in_datagrip*)   echo "DataGrip" ;;
    java_error_in_rubymine*)   echo "RubyMine" ;;
    java_error_in_clion*)      echo "CLion" ;;
    java_error_in_studio*)     echo "Android Studio" ;;
    java_error_in_dataspell*)  echo "DataSpell" ;;
    java_error_in_aqua*)       echo "Aqua" ;;
    java_error_in_fleet*)      echo "Fleet" ;;
    heapdump_*)                echo "Eclipse" ;;
    java_pid*.hprof)           echo "JVM (jmap)" ;;
    hs_err_pid*)               echo "JVM crash" ;;
    *)                         echo "" ;;
  esac
}

# Layer 2: parent path → app.
# Walk up parent dirs looking for known markers.
_hsweep_detect_by_path() {
  local path="$1"
  case "$path" in
    *"/Library/Logs/JetBrains/"*)              echo "JetBrains" ;;
    *"/Library/Application Support/JetBrains/"*) echo "JetBrains" ;;
    *"/.config/JetBrains/"*)                   echo "JetBrains" ;;
    *"/.cache/JetBrains/"*)                    echo "JetBrains" ;;
    *"/.gradle/"*)                             echo "Gradle daemon" ;;
    *"/.m2/"*)                                 echo "Maven" ;;
    *"/var/log/jenkins/"*)                     echo "Jenkins" ;;
    *"/jenkins/"*)                             echo "Jenkins" ;;
    *"/.android/"*)                            echo "Android tools" ;;
    *"/elasticsearch/"*)                       echo "Elasticsearch" ;;
    *"/tomcat/"*)                              echo "Tomcat" ;;
    *"/kafka/"*)                               echo "Kafka" ;;
    *"/cassandra/"*)                           echo "Cassandra" ;;
    *)                                         echo "" ;;
  esac
}

# Public: detect app for a .hprof file path.
# Layer 1 (filename) takes priority; if unknown, falls back to layer 2 (path).
hsweep_detect_app() {
  local path="$1"
  local enabled
  enabled="$(hsweep_config_get app_detection 2>/dev/null || echo enabled)"
  if [[ "$enabled" != "enabled" ]]; then
    echo "—"
    return 0
  fi

  local name
  name="$(basename "$path")"

  local app
  app="$(_hsweep_detect_by_filename "$name")"
  if [[ -n "$app" ]]; then
    echo "$app"
    return 0
  fi

  app="$(_hsweep_detect_by_path "$path")"
  if [[ -n "$app" ]]; then
    echo "$app"
    return 0
  fi

  echo "Unknown"
}
