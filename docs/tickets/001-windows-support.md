# #001 — Windows support

| | |
|---|---|
| **Category** | Platform & portability |
| **Priority** | Medium |
| **Complexity** | XL |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | — |

## Background

`heap-sweeper` is bash-only today (`#!/usr/bin/env bash`) and only handles macOS + Linux. JetBrains IDEs, Android Studio, and other JVM-based tooling are heavily used on Windows, so `.hprof` files accumulate there too. Users on Windows currently have no way to use this tool short of installing WSL.

ROADMAP entry: *"PowerShell port or WSL bridge. JVM-based IDEs (JetBrains, Android Studio) also generate `.hprof` on Windows. Investigate: `heap-sweeper.ps1` parallel impl sharing detect config, or single bash-on-WSL wrapper."*

## Goals

- Windows users can run `heap-sweeper` natively (PowerShell) or via documented WSL path
- Detection rules (`lib/detect.sh` patterns + paths) work for Windows-typical locations
- Scheduler integration works with Task Scheduler
- Notifications work with Windows toast notifications

## Acceptance criteria

- [ ] Choice committed in repo: PowerShell port vs. WSL wrapper vs. both
- [ ] If PowerShell: `heap-sweeper.ps1` implements the same CLI surface as bash version (`--scan-only`, `--delete-older-than`, `--review`, `--config`, `--schedule`, `--setup-notifications`)
- [ ] Detection covers JetBrains Windows paths (`%LOCALAPPDATA%\JetBrains`, `%USERPROFILE%\.gradle`, etc.)
- [ ] Scheduler uses Windows Task Scheduler (`schtasks` or PowerShell `ScheduledTasks` module)
- [ ] Notifications use `BurntToast` PowerShell module (or built-in `[Windows.UI.Notifications]`) with interactive-button fallback chain analogous to existing macOS/Linux 3-tier
- [ ] CI matrix adds `windows-latest` running PowerShell tests (Pester)
- [ ] README has a Windows install + usage section

## Implementation notes

Two viable approaches:

1. **PowerShell port** (`heap-sweeper.ps1`). Maintains a separate codebase but feels native on Windows. Shares config file format (`key=value`) and detection rules (replicated, drift risk).
2. **WSL wrapper** (`heap-sweeper.cmd`). Calls `wsl bash heap-sweeper`. Zero code duplication, but requires WSL install and exposes Linux paths, not Windows paths.

Recommended path: ship PowerShell port. Detection rules and config keys should live in a shared `share/detection-rules.json` (new) that both `lib/detect.sh` and `heap-sweeper.ps1` consume, eliminating drift. This requires refactoring `lib/detect.sh` to read from JSON via a small shim (or accept current divergence).

Files likely to touch / add:

- `heap-sweeper.ps1` (new — PowerShell entry point)
- `lib/win/*.ps1` (new — PowerShell module equivalents of `format.sh`, `config.sh`, `scan.ps1`, etc.)
- `share/detection-rules.json` (new — shared rule source)
- `lib/detect.sh` (refactor to read JSON, or leave as-is and accept duplication)
- `.github/workflows/ci.yml` (add `windows-latest` job, install Pester)
- `tests/win/*.Tests.ps1` (new — Pester tests for PowerShell port)
- `README.md` (Windows install + usage)

Open questions:

- Bash vs PowerShell config compatibility — does the file format need quoting differences?
- Notification icon — needs an `.ico` shipped in `share/`
- Path separator handling in shared JSON rules (`/` vs `\`)

## Out of scope

- Native Windows installer / MSI
- Chocolatey / winget packaging (separate ticket)
- Cygwin / MSYS2 support

## References

- ROADMAP.md section: `Platform & portability`
- BurntToast: https://github.com/Windos/BurntToast
- Pester: https://pester.dev/
