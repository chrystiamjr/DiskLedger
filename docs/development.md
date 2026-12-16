# Development & Building from Source

This guide is for developers building, running, or testing **DiskLedger** locally. End users looking to install the macOS app should download a prebuilt archive from [GitHub Releases](https://github.com/chrystiamjr/DiskLedger/releases/latest).

## Prerequisites

- **macOS** (Apple Silicon or Intel) with Xcode Command Line Tools (`xcode-select --install`)
- **Go 1.26+**
- **Node.js 22+** and **pnpm 10+**
- **Wails v2 CLI:**
  ```bash
  go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2
  ```
  Ensure `$(go env GOPATH)/bin` (usually `~/go/bin`) is on your `PATH`.

## Setup

```bash
git clone https://github.com/chrystiamjr/DiskLedger.git
cd DiskLedger
git config core.hooksPath .githooks
cd frontend && pnpm install && cd ..
```

## Live-Reload Development

```bash
wails dev
```

## Production Build

Build the unsandboxed macOS `.app` bundle (`build/bin/DiskLedger.app`):

```bash
wails build
```

For a universal binary (`arm64` + `amd64`):

```bash
wails build -platform darwin/universal -clean
```

If you have already run `cd frontend && pnpm build` and want to package offline without running `go mod tidy`:

```bash
wails build -m -nosyncgomod -s -clean
```

## Local Validation & Tests

Run the full policy validator (Go format/vet/tests+coverage, ESLint, `svelte-check`, Vitest coverage, Vite build, process script tests, and diff hygiene):

```bash
node scripts/verify-validation.mjs --base origin/main --out /tmp/diskledger-validation --allow-dirty
```

Run the deterministic E2E acceptance suite (real Go driver + headless Chrome UI captures + contract validation):

```bash
node scripts/e2e/run.mjs --out /tmp/diskledger-e2e --allow-dirty
```

Inspect the generated offline report at `/tmp/diskledger-e2e/evidence/index.html`.

For deeper CI policy details, coverage floors, and E2E contracts, see [Testing Playbook](engineering/testing-playbook.md).
