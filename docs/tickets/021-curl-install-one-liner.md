# #021 — `curl | bash` install one-liner

| | |
|---|---|
| **Category** | Distribution |
| **Priority** | Medium |
| **Complexity** | S |
| **Status** | Open |
| **Depends on** | `#020` (release tarballs must exist) |
| **Blocks** | — |

## Background

The lowest-friction install path for users who aren't using a package manager: one `curl` command. Common for CLI tools (rustup, nvm, ohmyzsh). Cheap to ship after `#020` provides release tarballs.

ROADMAP entry: *"`curl -fsSL https://.../install.sh | bash`."*

## Goals

- Single command installs the latest release into `~/.local/share/heap-sweeper` and symlinks `~/bin/heap-sweeper`
- Works with `curl` or `wget`
- Doesn't require sudo or root
- Verifies sha256 of downloaded tarball

## Acceptance criteria

- [ ] `install.sh` (new, separate from repo's existing local-source `install.sh`) lives at a stable URL — recommend `https://envolvosystems.github.io/heap-sweeper/install.sh` (GitHub Pages) or raw GitHub URL
- [ ] Script downloads the latest release tarball + sha256 from GitHub API
- [ ] Verifies checksum before extracting
- [ ] Installs files to `~/.local/share/heap-sweeper/` and symlinks `bin/heap-sweeper` into `~/bin` (or `INSTALL_PREFIX` env override)
- [ ] Detects PATH inclusion of `~/bin`; warns if missing
- [ ] Supports `--version vX.Y.Z` to pin a release
- [ ] Idempotent: re-running upgrades cleanly
- [ ] CI smoke test: workflow that builds a release, hosts on a temp file server, runs the install script in an Ubuntu + macOS runner, asserts `heap-sweeper --version` works

## Implementation notes

Naming concern: the repo already has `install.sh` (which installs from a git clone). To avoid confusion:

- Repo path: `scripts/install-remote.sh` (or similar)
- Published URL: `install.sh` (clean URL)
- Existing `install.sh` stays as the from-source installer

Script outline:

```bash
#!/usr/bin/env bash
set -euo pipefail
REPO="envolvosystems/heap-sweeper"
PREFIX="${INSTALL_PREFIX:-$HOME}"
VERSION="${1:-latest}"

# Resolve "latest" to a tag via GitHub API
if [[ "$VERSION" == "latest" ]]; then
  VERSION="$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" \
    | grep '"tag_name"' | head -1 | sed -E 's/.*"v?([^"]+)".*/\1/')"
fi

TARBALL="heap-sweeper-${VERSION}.tar.gz"
URL="https://github.com/$REPO/releases/download/v${VERSION}/${TARBALL}"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
curl -fsSL -o "$tmp/$TARBALL"        "$URL"
curl -fsSL -o "$tmp/$TARBALL.sha256" "$URL.sha256"

( cd "$tmp" && sha256sum --check "$TARBALL.sha256" ) || \
  ( cd "$tmp" && shasum -a 256 -c "$TARBALL.sha256" )

dest="$PREFIX/.local/share/heap-sweeper"
rm -rf "$dest"
mkdir -p "$dest"
tar -xzf "$tmp/$TARBALL" --strip-components=1 -C "$dest"

mkdir -p "$PREFIX/bin"
ln -sfn "$dest/bin/heap-sweeper" "$PREFIX/bin/heap-sweeper"

echo "Installed heap-sweeper $VERSION to $dest"
case ":$PATH:" in
  *":$PREFIX/bin:"*) ;;
  *) echo "Note: $PREFIX/bin is not on your PATH" ;;
esac
```

Files to touch / add:

- `scripts/install-remote.sh` (new)
- `.github/workflows/release.yml` (extend `#020`) — upload `install.sh` as a release asset too
- `README.md` — add the one-liner at the top of install instructions
- Optional: GitHub Pages workflow to serve the canonical `install.sh` URL

## Out of scope

- Auto-update mechanism (separate ticket if desired)
- Windows PowerShell equivalent (covered by `#001`)

## References

- ROADMAP.md section: `Distribution`
- Security note: communicate clearly that users should inspect the script before piping to bash
- Related: `#020` (releases), `#018` (Homebrew is the preferred macOS path)
