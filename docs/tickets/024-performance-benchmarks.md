# #024 — Performance benchmarks + parallel scan

| | |
|---|---|
| **Category** | Quality |
| **Priority** | Medium |
| **Complexity** | M |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | — |

## Background

On a tidy laptop, scanning `$HOME + /tmp + /var/tmp` is fast. On a build server or a developer machine with 1M+ files across many mounted volumes, the current sequential `find` per scan-root will be slow. We don't have measurements yet — that's the bigger problem.

ROADMAP entry: *"scan time on large disks (1M+ files); parallelize find per root path."*

## Goals

- Reproducible benchmarks that measure scan time at known scales
- Identify hotspots
- Parallelize scan-roots (one `find` per root in parallel)
- Document expected throughput

## Acceptance criteria

- [ ] `scripts/bench.sh` (new) generates a synthetic tree:
  - `--files N` (default 100k) total files across N subdirs
  - `--hprof-ratio P` (default 0.001) — fraction that are real `.hprof` matches
- [ ] Benchmark records wall time for:
  - Cold cache scan
  - Warm cache scan
  - Multi-root parallel scan (after impl)
- [ ] `lib/scan.sh` `hsweep_scan_run` parallelizes per-root using `wait` + named pipes (or simple `&` + `wait`)
- [ ] Parallel mode is configurable: `scan_parallelism=auto|N` (default auto = `nproc`)
- [ ] CI benchmark job runs nightly, posts results as artifact
- [ ] README "Performance" section with measured numbers

## Implementation notes

Sequential → parallel sketch in `hsweep_scan_run`:

```bash
# Start each root scan in background, feed each into a shared sink.
local -a pids
for path in "${paths[@]}"; do
  ( find "$path" ... -print0 2>/dev/null ) &
  pids+=( "$!" )
done
wait "${pids[@]}"
```

Tricky bit: `while read -d ''` consuming the merged stream. Use a sink file or named pipe; bash's process substitution `<()` works but you lose parallelism (they're sequenced in the consumer). Recommend: write each root's TSV to a temp file in parallel, then `cat` them together. Trade memory for parallelism.

Files to touch / add:

- `lib/scan.sh` — parallel implementation; toggle by `scan_parallelism` setting
- `lib/config.sh` — `scan_parallelism` default
- `scripts/bench.sh` (new)
- `.github/workflows/benchmark.yml` (new, scheduled nightly)
- `README.md` — performance numbers section

## Out of scope

- Inotify-based "live monitoring" (much bigger project)
- Indexing / caching of full filesystem (the system already has Spotlight / `locate` for this)
- Tuning `find` syscalls below userspace

## References

- ROADMAP.md section: `Quality`
- Related: `#022` (coverage may regress with parallelism — verify)
