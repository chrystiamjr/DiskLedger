# Changelog

All notable changes to **DiskLedger** are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and [Semantic Versioning](https://semver.org/).

## [0.2.0] - 2026-12-18

### Features
- **i18n:** add en-US and pt-BR localization with parity gate and promote reminder (`c8c3aee`)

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
