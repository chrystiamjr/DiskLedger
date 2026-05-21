# Roadmap

Enhancements planned post-v1. Organized by category, ordered roughly by user value.

## Platform & portability

- **Windows support** — PowerShell port or WSL bridge. JVM-based IDEs (JetBrains, Android Studio) also generate `.hprof` on Windows. Investigate: `heap-sweeper.ps1` parallel impl sharing detect config, or single bash-on-WSL wrapper.
- **BSD/FreeBSD compatibility** — adjust `find`/`stat` differences if there's demand.
- **Container/Docker mode** — `--container` flag to scan bind-mounted volumes from running JVM containers.

## Detection & categorization

- **Content validation** — parse `.hprof` magic header (or use `jhat`) to confirm format validity. Skip corrupted/truncated dumps.
- **More apps** — Solr, Cassandra, Kafka, Hadoop, Spark, Flink, Logstash, Spring Boot apps, Confluence/Jira/Bitbucket (all Atlassian), Tomcat `catalina.out` cross-reference.
- **JVM version detection** — extract JVM version from dump header to suggest compatible analyzer tools.

## Analysis (not just cleanup)

- **Quick stats mode** — `heap-sweeper --stats` summary outside TUI: top 10 largest, distribution by app, distribution by age.
- **Open in analyzer** — keyboard shortcut "open in Eclipse MAT / VisualVM" before deleting, for last-minute investigation.
- **Compression** — gzip `.hprof` instead of deleting (80%+ space saving, dump still analyzable later).

## UX

- **Undo last delete** — `heap-sweeper --undo` restores last batch from `~/.Trash` (macOS) / freedesktop trash spec (Linux). Implies moving to trash by default instead of `rm`.
- **Trash vs hard delete setting** — toggle between trash (safe default) and `rm`. Implementation differs per OS (`trash` CLI macOS, `gio trash` Linux).
- **Schedule dry-run preview** — when configuring schedule, show "next run will scan X, Y, Z paths and notify if total exceeds N MB".
- **Themes / color schemes** — user-configurable.
- **i18n** — pt-BR + en-US locale detection.

## Notifications

- **Email digest** — weekly summary email, even without action taken.
- **Slack / generic webhook** — for server / shared dev environments.
- **macOS Focus mode awareness** — suppress notifications during DND / Focus.

## Distribution

- **Homebrew tap** — `brew install envolvosystems/tap/heap-sweeper`.
- **APT / RPM packages** — Linux distros.
- **Automated GitHub Releases** — tags, changelog, checksums.
- **curl install one-liner** — `curl -fsSL https://.../install.sh | bash`.

## Quality

- **Coverage report** — `kcov` or `bashcov` in CI.
- **Mutation testing** — optional, low priority.
- **Performance benchmarks** — scan time on large disks (1M+ files); parallelize `find` per root path.
- **Signed releases / GPG signing** — for distribution.

## Generalization

- **`dump-sweeper`** — extend beyond `.hprof` to any crash dump: `core.*`, `*.dmp`, `*.minidump`, Node `*.heapsnapshot`, etc. Evaluate as config-driven plugin system within heap-sweeper vs. separate fork.
