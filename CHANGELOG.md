# Changelog

All notable changes to **DiskLedger** are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and [Semantic Versioning](https://semver.org/).

## [0.4.0] - 2027-01-01

### Features
- **report:** add local scan history and before-vs-after diff (`714cf0a`)
- **release:** automate Homebrew Cask tap distribution (`009b2c3`)
- **package-stores:** add modern package stores, agent worktrees, and age filter (`2400714`)
- **guided-views:** add read-only container and Xcode detail views (`2d391e6`)
- **ai-radar:** add read-only local AI/LLM model and cache detection (`acf74bb`)

### Performance & Refactor
- deepen scanner dfs, unify app state paths, and harden tooling (`1c7467f`)
- unify env config, single safety authority, scanner core, and history e2e (`836b193`)
- deepen core Go, Svelte, and E2E architecture modules (`613f77c`)

### Documentation
- **roadmap:** defer Apple Developer code signing and notarization (`149245c`)

### CI & Tooling
- **bridge:** make scan cancellation test deterministic on fast runners (`ad47b62`)
- **e2e:** automate AI/LLM radar UI and guardrail verification (`049ce7d`)

## [0.3.0] - 2026-12-28

### Features
- **scanner:** add macOS getattrlistbulk walker and APFS private size (`1da3f0c`)

### Fixes
- **scanner:** call Darwin getattrlist/getattrlistbulk via libSystem wrappers (`6db405d`)

### Documentation
- add AGENTS.md repository guidelines (`695389f`)

### CI & Tooling
- **release-train:** sync origin/main into release branch before changelog update (`2a735e2`)

## [0.2.0] - 2026-12-28

### Features
- **report:** add Export popover menu, toast feedback, and i18n (`367842e`)
- **bridge:** expose ExportDiagnosticReport with native SaveFileDialog (`0c387d4`)
- **report:** add redacted JSON v1 and localized Markdown report builder (`01f3dcb`)
- **snapshots:** add APFS local snapshots drawer, quarantine callout, and i18n (`92781af`)
- **bridge:** expose ListLocalSnapshots binding for Wails frontend (`0afa930`)
- **snapshots:** add read-only APFS local snapshots parser and runner (`35cff9d`)
- **i18n:** add en-US and pt-BR localization with parity gate and promote reminder (`c8c3aee`)

### Fixes
- **ci:** bind /reviewed against head commit date instead of PR updated_at (`45bede1`)
- **report:** silence misspell false positive on Portuguese label (`7db03bb`)
- **report:** guard Markdown thin command, pending snapshot fallback, and DisplayPath test (`98735a1`)
- **report:** include not_scanned in attention and handle Fprintf errcheck (`ca5a2f8`)
- **snapshots:** pass context.Background instead of nil in test (`6b5ef34`)
- **snapshots:** harden tmutil parsing, ScanHub overflow, a11y, and whitespace (`c9123c7`)
- **snapshots:** hide ScanHub snapshot pill on pre-scan dumps tab (`640b823`)

### CI & Tooling
- **release-train:** auto-sync open promotion PR on push to control-room (`d6d89b4`)

## [0.1.0] - 2026-12-16

### Features
- Migrate DiskLedger to a native Go + Wails v2 + Svelte 5 macOS desktop application (`internal/{config,classify,policy,scanner,quarantine,bridge}`, `frontend/`).
- Add explicit **Iniciar Varredura** launch hub with uniform idle ring and SVG circular progress indicator.
- Add persistent **Configurações** (`~/.config/diskledger/settings.json`) with category presets, native macOS directory picker, scan limits, and large-file threshold.
- Add clickable **`? Cores`** legend popover, red critical-risk warnings (`Docker.raw`, `.qcow2`, `/System`, `.git`, backups), and compact leaf breadcrumbs.

### CI & Tooling
- Add contract-driven validation policy (`.github/validation-policy.json`), comparable coverage baselines (80% floor), `golangci-lint`, ESLint, and Vitest coverage.
- Add immutable solo-maintainer `human-review` check (`/reviewed` / `/revoke-review`) and hybrid deterministic Tier 1 desktop E2E acceptance (`DL-E2E-01`).
- Add universal macOS release workflow (`DiskLedger-v*-macos-universal.zip` + `SHA256SUMS.txt`).
