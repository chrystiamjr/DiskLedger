# heap-sweeper

TUI utility to find, identify, and clean up JVM heap dump files (`.hprof`) on macOS and Linux.

JVM crashes from JetBrains IDEs, Android Studio, Eclipse, Gradle daemons, Tomcat, Jenkins, etc. leave large `.hprof` files scattered across disk. Each can be hundreds of MB to multiple GB. `heap-sweeper` finds them, identifies which app produced them, and lets you review and remove selectively.

## Features

- Interactive TUI (no flags needed — just run `heap-sweeper`)
- Cross-platform: macOS, Linux (bash 3.2+)
- App detection by filename + path heuristics (JetBrains, Android Studio, Eclipse, Gradle, Maven, Jenkins, ...)
- Per-file selection with bulk shortcuts (mark all older than N days, etc.)
- Configurable scan paths, minimum file age, minimum file size
- Scheduled auto-scan with desktop notifications (launchd / systemd / cron)
- 3-tier notification fallback (interactive buttons → informative → log/email)
- Headless mode for scripting / CI
- Append-only audit log of every deletion

## Install

```bash
git clone <repo-url> ~/Workspace/envolvosystems/heap-sweeper
cd ~/Workspace/envolvosystems/heap-sweeper
./install.sh                          # symlinks to /usr/local/bin (sudo if needed)
# or:
INSTALL_PREFIX=~/bin ./install.sh     # symlinks to ~/bin
```

Uninstall:

```bash
./uninstall.sh
```

## Usage

Interactive (default):

```bash
heap-sweeper
```

Headless / scripting:

```bash
heap-sweeper --scan-only                       # list, no prompt
heap-sweeper --delete-older-than 30            # delete > 30d, no prompt
heap-sweeper --paths "$HOME,/tmp" --scan-only  # override scan paths
heap-sweeper --config set min_age_days 14      # tweak settings
heap-sweeper --schedule enable 7               # run every 7 days
heap-sweeper --setup-notifications             # configure desktop alerts
heap-sweeper --help
```

## Config

`~/.config/heap-sweeper/config.conf`. Edit via Settings menu in TUI or `--config set <key> <value>`.

## Logs

- Deletion audit: `~/.local/state/heap-sweeper/cleanup-YYYY-MM-DD.log`
- Notification fallback: `~/.local/state/heap-sweeper/notifications.log`
- Last scan cache: `~/.cache/heap-sweeper/last-scan.tsv`

## Requirements

- bash 3.2+
- `find`, `stat`, `du` (POSIX or GNU)
- Optional (auto-detected for enhanced features):
  - macOS: `terminal-notifier` (interactive notifications) — `brew install terminal-notifier`
  - Linux: `notify-send` with actions support (libnotify >= 0.7.9) — `apt install libnotify-bin`

## Development

```bash
shellcheck -x bin/heap-sweeper lib/*.sh
bats tests/
```

CI runs the same on every push (matrix: macOS + Ubuntu). See `.github/workflows/ci.yml`.

## License

MIT — see `LICENSE`.

## Roadmap

See `ROADMAP.md` for planned enhancements (Windows support, undo, trash-vs-delete, compression, etc.).
