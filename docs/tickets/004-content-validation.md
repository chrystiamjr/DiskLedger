# #004 — `.hprof` content validation

| | |
|---|---|
| **Category** | Detection & categorization |
| **Priority** | Medium |
| **Complexity** | S |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | — |

## Background

Today we trust the `.hprof` extension. A user could have an empty placeholder, a truncated dump (process killed mid-write), or a file mis-named with the extension. Reporting a 0-byte truncated dump as "2.1 GB Eclipse heap dump" is misleading. A magic-header check would let us classify each match as `valid | truncated | not-an-hprof`.

ROADMAP entry: *"parse .hprof magic header (or use jhat) to confirm format validity. Skip corrupted/truncated dumps."*

## Goals

- Each scan result is validated against the HPROF binary format header
- Invalid files appear in the TUI with a distinct flag (or are excluded by default with an opt-in flag)
- Validation is fast (does not read entire file)

## Acceptance criteria

- [ ] `lib/scan.sh` gains `hsweep_scan_validate_hprof <path>` returning `valid|truncated|not-hprof`
- [ ] TSV emitted by `hsweep_scan_run` includes a validity column when validation is enabled
- [ ] New config key `validate_hprof_header=true` (default `true`) in `hsweep_config_defaults`
- [ ] TUI table renders a `!` marker in the SEL column for invalid files
- [ ] `--scan-only` output keeps backward-compatible 4-column TSV unless `--validate` flag is passed
- [ ] `bats` test asserts:
  - valid file with `JAVA PROFILE 1.0.2\0` header → `valid`
  - file with garbage first 19 bytes → `not-hprof`
  - file < 100 bytes → `truncated`

## Implementation notes

HPROF binary format starts with a null-terminated ASCII string identifying the format version, then a 4-byte size-of-identifiers field, then a high/low 32-bit timestamp. Common header strings:

```
JAVA PROFILE 1.0.0\0
JAVA PROFILE 1.0.1\0
JAVA PROFILE 1.0.2\0
JAVA PROFILE 1.0.3\0
```

Cheap validation: read the first 32 bytes and check they start with `JAVA PROFILE 1.0`.

```bash
hsweep_scan_validate_hprof() {
  local path="$1"
  local size
  size="$(hsweep_file_size_bytes "$path")"
  if (( size < 32 )); then echo truncated; return; fi
  local header
  header="$(head -c 32 -- "$path" 2>/dev/null)"
  case "$header" in
    "JAVA PROFILE 1.0"*) echo valid ;;
    *)                   echo not-hprof ;;
  esac
}
```

Files to touch:

- `lib/scan.sh` — add validation function, integrate into `hsweep_scan_run` gated on config
- `lib/config.sh` — add `validate_hprof_header` default
- `lib/tui.sh` — render `!` marker, optionally exclude invalid from delete selection
- `tests/scan.bats` or new `tests/validate.bats` — header check cases
- `tests/helpers.bash` `make_hprof` — extend to optionally inject a valid magic header (`make_hprof_valid`)

## Out of scope

- Full HPROF parsing (records, instance dumps, etc.) — `jhat` does that
- JVM version detection from the dump (covered by `#006`)

## References

- ROADMAP.md section: `Detection & categorization`
- HPROF binary format reference: https://hg.openjdk.org/jdk/jdk/file/tip/src/hotspot/share/services/heapDumper.cpp
- Related ticket: `#006` (JVM version detection — same header parsing extends here)
