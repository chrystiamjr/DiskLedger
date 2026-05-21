# #006 — JVM version detection from dump

| | |
|---|---|
| **Category** | Detection & categorization |
| **Priority** | Low |
| **Complexity** | M |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | `#008` (loose: analyzer selection benefits from JVM version) |

## Background

The HPROF format embeds the JVM version that produced the dump. Surfacing this lets us:
- Suggest the right analyzer tool (`#008`) — e.g., old MAT versions can't open dumps from new JVMs.
- Help users tell apart dumps from different JVMs co-existing on the same machine (e.g., a Spring Boot app on JDK 17 vs. a legacy Tomcat on JDK 8).

ROADMAP entry: *"extract JVM version from dump header to suggest compatible analyzer tools."*

## Goals

- Each scan result carries a JVM version field
- TUI optionally shows JVM version as a column
- Version detection is fast (does not require full dump parse)

## Acceptance criteria

- [ ] `lib/scan.sh` (or new `lib/jvm.sh`) gains `hsweep_jvm_version_from_hprof <path>` returning a version string (e.g., `1.8.0_362`, `17.0.7`, `21.0.1`) or `unknown`
- [ ] Detection reads only the first ~2KB of the file (HPROF header + early system property records)
- [ ] TSV from `hsweep_scan_run` includes a JVM version column when detection is enabled
- [ ] New config key `detect_jvm_version=true` (default `true`)
- [ ] TUI gains an optional `JVM` column (toggle via Settings or column-config setting)
- [ ] `bats` test covers: valid dump with embedded `java.version`, dump missing the field, truncated file → `unknown`

## Implementation notes

HPROF binary format: header → series of records. The first records typically include `HPROF_GC_ROOT_*` and `HPROF_TRACE`, but JVM properties (including `java.version`) are written as records too. Extracting them requires walking the record stream up to the first system-property record.

Two viable approaches:

1. **Pure-bash parser** of the first N KB. Read the magic header (version `1.0.x`), then the identifier-size, then loop records reading tag + timestamp + length. Find a string record matching `java.version`. Complex but no deps.
2. **Delegate to `jhat`** if installed (`command -v jhat`). Run `jhat -version <file>` or parse `jhat`'s textual dump. Adds a dependency and is slow.

Recommend approach 1 with a fallback to approach 2 if header parsing fails.

Helper to read big-endian uint32 from a file offset in pure bash:

```bash
_read_u32_be() {
  local file="$1" offset="$2"
  local hex
  hex="$(dd if="$file" bs=1 skip="$offset" count=4 2>/dev/null | xxd -p)"
  printf '%d' "0x$hex"
}
```

Files to touch / add:

- `lib/jvm.sh` (new) — version extraction function
- `lib/scan.sh` — integrate, extend TSV
- `lib/config.sh` — `detect_jvm_version` default
- `lib/tui.sh` — optional column
- `tests/jvm.bats` (new)
- `tests/fixtures/` — checked-in tiny fixture `.hprof` with known headers (synthesize with hex dump)

## Out of scope

- Extracting other JVM args / system properties (separate ticket if needed)
- Inferring analyzer compatibility matrix (handled in `#008`)

## References

- ROADMAP.md section: `Detection & categorization`
- HPROF format: https://hg.openjdk.org/jdk/jdk/file/tip/src/hotspot/share/services/heapDumper.cpp
- Related: `#004` (validation shares header parsing), `#008` (consumes version output)
