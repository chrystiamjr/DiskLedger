# DiskLedger Roadmap

Planned enhancements for **DiskLedger** (Go + Wails v2 + Svelte 5 desktop app), organized by area.

## Distribution & macOS Packaging

- **Automated GitHub Releases** *(Shipped)* — tagged builds producing universal (`arm64` + `amd64`) macOS `.dmg` / `.zip` artifacts with SHA-256 checksums.
- **Code Signing & Notarization** — Apple Developer ID signing and notarization so macOS Gatekeeper accepts downloaded builds without warnings.
- **Homebrew Cask** — `brew install --cask chrystiamjr/tap/diskledger`.

## Diagnostics & Storage Intelligence

- **`.hprof` Header Validation & JVM Version Detection** — parse `.hprof` magic headers to skip truncated dumps and detect the originating JVM version.
- **More Crash Dump Formats** — extend guided/reversible dump scanning to `.heapsnapshot` (Node/V8), `.dmp`, and `.core` files with per-format toggles in Settings.
- **APFS Local Snapshots Panel** *(Shipped)* — read-only inspection of Time Machine local snapshots (`tmutil listlocalsnapshots /`) to explain non-reclaimed purgeable space.
- **Guided Docker & Xcode Detail Views** — show safe read-only breakdown hints for Docker images/build cache and unused CoreSimulator runtimes.

## Desktop UX & Controls

- **Localization (i18n)** *(Shipped)* — language switch between `pt-BR` and `en-US` in **Configurações**.
- **Export Diagnostic Report** *(Shipped)* — save a read-only JSON or Markdown storage summary from the GUI for sharing or historical tracking.
- **Quarantine Retention Reminder** — optional indicator when items have stayed in Quarantine for more than N days without being restored or purged.
- **Custom Keyboard Shortcuts** — quick navigation between tabs, drill-down back, and Inspector actions.

## Quality & Cross-Platform Exploration

- **Scanner Benchmarks** — reproducible Go benchmarks (`go test -bench`) on large synthetic directory trees to tune worker pool concurrency and memory usage.
- **Linux & Windows Evaluation** — assess Wails desktop portability and platform-specific safety policies beyond macOS APFS/TCC.
