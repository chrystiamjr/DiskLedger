# #009 — Compress instead of delete

| | |
|---|---|
| **Category** | Analysis |
| **Priority** | High |
| **Complexity** | M |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | — |

## Background

A `.hprof` file compresses extremely well (>80% with gzip, >90% with zstd) because heap dumps are mostly zeros and structured records. Compression is a safer middle ground than deletion: the user reclaims most of the disk space but can still open the dump later in MAT/VisualVM (both support `.hprof.gz` directly).

This pairs well with `#010` (undo) and `#011` (trash) — compression is a non-destructive "soft delete" that doesn't require trash semantics.

ROADMAP entry: *"gzip .hprof instead of deleting (80%+ space saving, dump still analyzable later)."*

## Goals

- New TUI command `z` (compress) on the review screen
- New CLI flag `--compress-older-than N` analogous to `--delete-older-than`
- Compressed files (`.hprof.gz` or `.hprof.zst`) remain in place; metadata preserved (mtime)
- Subsequent scans treat compressed dumps as already-handled (excluded from future cleanup)

## Acceptance criteria

- [ ] `lib/scan.sh` matches `*.hprof` only, never `*.hprof.gz` (already true; verify)
- [ ] New CLI flag `--compress-older-than N` compresses matching files
- [ ] TUI review loop accepts `z` to compress selected items
- [ ] Compression preserves original mtime (`touch -r original.hprof original.hprof.gz` then delete original)
- [ ] Compression algorithm configurable: `compression_format=gzip` (default) or `zstd` if `zstd` is available
- [ ] Audit log entry distinguishes COMPRESS from DELETE: `<timestamp> COMPRESS <orig_path> <orig_size> <new_size> <app>`
- [ ] `bats` test creates a real `.hprof`, compresses, asserts:
  - `.hprof.gz` (or `.zst`) exists
  - Original `.hprof` is gone
  - mtime matches original
  - Compressed size < original size

## Implementation notes

New helper in `lib/scan.sh` (or new `lib/compress.sh`):

```bash
hsweep_compress_file() {
  local path="$1"
  local format
  format="$(hsweep_config_get compression_format 2>/dev/null || echo gzip)"
  case "$format" in
    zstd) command -v zstd >/dev/null || { hsweep_log_error "zstd not installed"; return 1; }
          zstd -q --rm "$path" ;;
    gzip|*) gzip -- "$path" ;;
  esac
}
```

`gzip` and `zstd --rm` both replace the file and preserve mtime by default. Verify with the bats test.

Pair with `#011`: if `delete_mode=trash`, compress should still write the `.gz` and trash the original (not delete). This is conceptually still a "compress" action, just with a safety net on the original.

Files to touch / add:

- `lib/compress.sh` (new) or extend `lib/scan.sh`
- `lib/config.sh` — `compression_format` default
- `lib/tui.sh` — add `z` command in review loop; update help text
- `bin/heap-sweeper` — `--compress-older-than` arg + dispatcher; `_run_compress_older_than`
- `tests/compress.bats` (new)
- `README.md` — document compression workflow

## Out of scope

- Re-expanding a compressed dump from inside the TUI (user can `gunzip` manually)
- Compression of files already in trash (would defeat the purpose)
- Tarballing multiple dumps together

## References

- ROADMAP.md section: `Analysis (not just cleanup)`
- Eclipse MAT can open `.hprof.gz` directly
- Related: `#010` (undo), `#011` (trash semantics)
