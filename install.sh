#!/usr/bin/env bash
# install.sh — symlink bin/heap-sweeper to a PATH directory.
#
# Override target with INSTALL_PREFIX env var:
#   INSTALL_PREFIX=~/bin ./install.sh
set -euo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TARGET_DIR="${INSTALL_PREFIX:-/usr/local/bin}"
BIN_SRC="$REPO/bin/heap-sweeper"
BIN_DST="$TARGET_DIR/heap-sweeper"

if [[ ! -f "$BIN_SRC" ]]; then
  printf 'error: %s not found\n' "$BIN_SRC" >&2
  exit 1
fi

if [[ ! -d "$TARGET_DIR" ]]; then
  printf 'Target directory does not exist: %s\n' "$TARGET_DIR" >&2
  printf 'Create it first or set INSTALL_PREFIX=~/bin\n' >&2
  exit 1
fi

if [[ ! -w "$TARGET_DIR" ]]; then
  printf 'No write permission for %s\n' "$TARGET_DIR" >&2
  printf 'Re-run with sudo, or use: INSTALL_PREFIX=~/bin ./install.sh\n' >&2
  exit 1
fi

chmod +x "$BIN_SRC"
ln -sfn "$BIN_SRC" "$BIN_DST"

printf 'Installed: %s -> %s\n' "$BIN_DST" "$BIN_SRC"

# Verify it's on PATH.
case ":$PATH:" in
  *":$TARGET_DIR:"*) ;;
  *) printf 'Warning: %s is not on your PATH. Add it to your shell rc.\n' "$TARGET_DIR" >&2 ;;
esac
