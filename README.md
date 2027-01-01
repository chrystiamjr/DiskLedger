# DiskLedger

Native macOS desktop application built with Go, Wails v2, and Svelte 5 for safe disk diagnostics, JVM heap dump (`.hprof`) cleanup, and two-stage reversible quarantine.

`DiskLedger` (formerly `heap-sweeper`) opens on an explicit **Iniciar Varredura** hub without auto-scanning, inspects high-impact developer storage areas (Docker, Xcode CoreSimulator, Gradle, npm/Yarn, caches, Downloads, Workspace, Applications, and custom folders), and enforces a strict backend safety policy before any file is moved or removed.

## Download & Install (macOS)

### Homebrew Cask (Recommended)

Install from the official tap (downloads the universal GitHub Release archive with SHA-256 verification):

```bash
brew install --cask chrystiamjr/tap/diskledger
```

*(If Homebrew 7+ prompts to trust third-party taps, run `brew trust chrystiamjr/tap` first.)*

To update later:

```bash
brew upgrade --cask diskledger
```

Because community releases are not Apple Developer notarized yet, clear the macOS quarantine attribute on first launch:

```bash
xattr -dr com.apple.quarantine /Applications/DiskLedger.app
```

### Manual Download

1. Download the latest `DiskLedger-v*-macos-universal.zip` from **[GitHub Releases](https://github.com/chrystiamjr/DiskLedger/releases/latest)**.
2. Unzip the archive and drag `DiskLedger.app` into `/Applications`.
3. Clear the macOS quarantine attribute on first launch:
   ```bash
   xattr -dr com.apple.quarantine /Applications/DiskLedger.app
   ```
4. *(Optional)* Verify the archive checksum against `SHA256SUMS.txt` from the same release:
   ```bash
   shasum -a 256 -c SHA256SUMS.txt
   ```

### Optional macOS Permissions

- To measure macOS TCC-protected directories (such as `~/Library/Mail` or `~/Library/Safari`), grant **Full Disk Access** to `DiskLedger.app` in **System Settings → Privacy & Security → Full Disk Access**.

## Highlights

- **Explicit Start Scan + Progress Hub:** Runs a unified read-only scan on demand with live circular progress, active path readout, and cancel support preserving partial results.
- **Visual Risk Indicators:** Clickable **`? Cores`** legend and red warnings protect critical assets like `Docker.raw`, `.qcow2`, `/System`, `.git`, and backups from accidental deletion.
- **Two-Stage Reversible Quarantine:** Eligible items are atomically staged on the same volume with byte-for-byte restore, explicit purge confirmation, and daily append-only audit logs.
- **Persistent Settings:** Configure presets, custom folders, exclusions, scan limits, and large-file thresholds directly in the **Configurações** tab.

## Documentation

| Document | Contents |
| --- | --- |
| [Features & Safety Model](docs/features-and-safety.md) | Detailed features, two-stage quarantine safety guarantees, configuration paths, and APFS/macOS caveats |
| [Development Guide](docs/development.md) | Prerequisites, building from source (`wails dev` / `wails build`), local validation, and E2E runs |
| [Architecture](ARCHITECTURE.md) | System overview, Go/Svelte module layout, and backend safety trust boundaries |
| [Contributing](CONTRIBUTING.md) | Git hooks, safety invariants, validation policy, and PR human-review workflow |
| [Testing Playbook](docs/engineering/testing-playbook.md) | Coverage floors, comparable base policy, and Tier 1 E2E acceptance contracts |
| [Human Review Delivery](docs/engineering/human-review-delivery.md) | Maintainer `/reviewed` and `/revoke-review` immutable check workflow |
| [Roadmap](ROADMAP.md) | Planned post-v0.1.0 enhancements |

## License

MIT — see [LICENSE](LICENSE).
