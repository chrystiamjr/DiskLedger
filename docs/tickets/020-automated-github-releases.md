# #020 — Automated GitHub Releases

| | |
|---|---|
| **Category** | Distribution |
| **Priority** | High |
| **Complexity** | M |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | `#018` (Homebrew), `#019` (deb/rpm), `#021` (curl install), `#025` (signed releases) |

## Background

`#018`, `#019`, `#021`, and `#025` all depend on having reliable, versioned, downloadable release artifacts. A `release.yml` workflow that triggers on git tag push and produces a tarball, checksums, and changelog is the foundational piece.

ROADMAP entry: *"tags, changelog, checksums."*

## Goals

- Tag push triggers a GitHub Release
- Release artifacts: `heap-sweeper-<ver>.tar.gz` + `heap-sweeper-<ver>.tar.gz.sha256`
- Auto-generated changelog from conventional commits since the previous tag
- Semantic version validation: tag must be `vX.Y.Z`

## Acceptance criteria

- [ ] `.github/workflows/release.yml` triggers on `push: tags: [ 'v*.*.*' ]`
- [ ] Build step packages `bin/`, `lib/`, `share/`, `README.md`, `ROADMAP.md`, `LICENSE`, `install.sh`, `uninstall.sh` into a tarball
- [ ] Excludes `tests/`, `.git*`, `docs/`, `.github/`
- [ ] Generates `.sha256` checksum file
- [ ] Generates `CHANGELOG.md` section for this release using `git log --pretty` filtered by conventional commit prefix (feat/fix/docs/refactor/test/perf/build/conf)
- [ ] Creates a GitHub Release with body = changelog section + attached tarball + checksum
- [ ] Tag format enforced: workflow fails if tag is not `vX.Y.Z`
- [ ] `VERSION` constant in `bin/heap-sweeper` is asserted to match the tag (fail if mismatch)

## Implementation notes

Workflow skeleton:

```yaml
name: Release
on:
  push:
    tags: [ 'v*.*.*' ]
permissions:
  contents: write
jobs:
  release:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with: { fetch-depth: 0 }
      - name: Validate version matches tag
        run: |
          tag="${GITHUB_REF#refs/tags/v}"
          src_ver="$(grep '^HEAP_SWEEPER_VERSION=' lib/tui.sh | cut -d'"' -f2)"
          [ "$tag" = "$src_ver" ] || { echo "tag $tag != src $src_ver"; exit 1; }
      - name: Build tarball
        run: ./.github/scripts/build-release.sh "$GITHUB_REF_NAME"
      - name: Generate changelog
        run: ./.github/scripts/changelog.sh "$GITHUB_REF_NAME" > release-notes.md
      - name: Create release
        uses: softprops/action-gh-release@v2
        with:
          body_path: release-notes.md
          files: |
            dist/heap-sweeper-*.tar.gz
            dist/heap-sweeper-*.tar.gz.sha256
```

Version constant: today `HEAP_SWEEPER_VERSION` lives in `lib/tui.sh`. Move it to `lib/version.sh` (new) for a stable single source of truth.

Files to touch / add:

- `.github/workflows/release.yml` (new)
- `.github/scripts/build-release.sh` (new) — tarball + checksums
- `.github/scripts/changelog.sh` (new) — conventional-commit-filtered git log
- `lib/version.sh` (new) — exported `HEAP_SWEEPER_VERSION`
- `lib/tui.sh` — source `version.sh` instead of defining the constant
- `bin/heap-sweeper` — source `version.sh`
- `CHANGELOG.md` (new, seeded with current state)
- `README.md` — link to releases page

## Out of scope

- Signed releases (separate ticket `#025`)
- Multi-arch binaries (we're a bash script, single tarball is enough)
- Pre-release / RC support (could be a follow-up: trigger on `v*.*.*-rc*`)

## References

- ROADMAP.md section: `Distribution`
- softprops/action-gh-release: https://github.com/softprops/action-gh-release
- Conventional Commits: https://www.conventionalcommits.org/
- Blocks: `#018`, `#019`, `#021`, `#025`
