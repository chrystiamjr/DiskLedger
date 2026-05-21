# #018 — Homebrew tap

| | |
|---|---|
| **Category** | Distribution |
| **Priority** | High |
| **Complexity** | M |
| **Status** | Open |
| **Depends on** | `#020` (automated GitHub Releases — Homebrew formulas reference release tarballs) |
| **Blocks** | — |

## Background

macOS users overwhelmingly install CLIs via Homebrew. Today they must `git clone` and run `install.sh` manually — friction. Publishing a tap (`envolvosystems/tap/heap-sweeper`) unlocks `brew install`.

ROADMAP entry: *"`brew install envolvosystems/tap/heap-sweeper`."*

## Goals

- Public tap repo at `github.com/envolvosystems/homebrew-tap`
- `brew install envolvosystems/tap/heap-sweeper` works on a clean Mac
- Formula auto-updates when a new release is published

## Acceptance criteria

- [ ] New repo `homebrew-tap` created under `envolvosystems` org with a `Formula/heap-sweeper.rb` file
- [ ] Formula installs `bin/heap-sweeper`, `lib/*.sh`, `share/*` correctly using `libexec` pattern
- [ ] Formula declares optional dependency `terminal-notifier` (for interactive notifications)
- [ ] `brew test heap-sweeper` runs `heap-sweeper --version` and asserts output
- [ ] CI in the tap repo runs `brew audit` + `brew install --build-from-source` on each PR
- [ ] heap-sweeper repo CI (or a release workflow) bumps the formula's `url` + `sha256` on each release (`#020` provides the artifact)
- [ ] README adds a "Install via Homebrew" section

## Implementation notes

Formula skeleton:

```ruby
class HeapSweeper < Formula
  desc "Find and clean JVM heap dump (.hprof) files"
  homepage "https://github.com/envolvosystems/heap-sweeper"
  url "https://github.com/envolvosystems/heap-sweeper/archive/refs/tags/v1.0.0.tar.gz"
  sha256 "..."
  license "MIT"

  def install
    libexec.install "bin", "lib", "share"
    bin.write_exec_script libexec/"bin/heap-sweeper"
  end

  test do
    assert_match "heap-sweeper", shell_output("#{bin}/heap-sweeper --version")
  end
end
```

`write_exec_script` creates a wrapper that sources the libexec layout — handles the script's relative `lib/` path lookup correctly.

Files to touch / add:

- New repo: `envolvosystems/homebrew-tap/Formula/heap-sweeper.rb`
- heap-sweeper repo: `.github/workflows/release.yml` (or extend `ci.yml`) — bump formula on release tag
- `README.md` — install instructions

## Out of scope

- Submitting to homebrew-core (much higher bar; tap-only for v1)
- Cask version (heap-sweeper is a CLI, not an app)

## References

- ROADMAP.md section: `Distribution`
- Tap docs: https://docs.brew.sh/Taps
- Related: `#020` (release tarballs are formula's URL source)
