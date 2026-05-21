# #003 — Container / Docker scan mode

| | |
|---|---|
| **Category** | Platform & portability |
| **Priority** | Low |
| **Complexity** | L |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | — |

## Background

JVM workloads running inside Docker containers (Tomcat, Elasticsearch, Kafka, Spring Boot apps) leave `.hprof` files on host bind-mount paths. Today the user has to manually figure out the mount path and pass it via `--paths`. A native Docker mode would enumerate running containers, identify mounted volumes for known JVM image patterns, and scan automatically.

ROADMAP entry: *"`--container` flag to scan bind-mounted volumes from running JVM containers."*

## Goals

- `heap-sweeper --container` lists running Docker containers whose image is JVM-based
- The flag auto-resolves their bind-mount paths on the host
- Each container's heap dumps appear in the TUI with the container name as the "app"

## Acceptance criteria

- [ ] `--container` flag implemented in `bin/heap-sweeper`
- [ ] Requires `docker` CLI to be installed; degrades with a clear error otherwise
- [ ] Detects JVM containers by inspecting `docker inspect` (Cmd contains `java`, Env has `JAVA_HOME`, image name matches `*tomcat*`, `*jenkins*`, etc.)
- [ ] Bind-mount enumeration uses `docker inspect -f '{{json .Mounts}}'`
- [ ] TUI table shows container name in the APP column when scan came from a container path
- [ ] `bats` test mocks `docker` CLI and asserts path enumeration
- [ ] README documents the flag + the JVM-detection heuristic

## Implementation notes

Add a new module `lib/container.sh` exposing:

```bash
hsweep_container_list_jvm() { ... }       # echo container_name TAB host_mount_path
hsweep_container_resolve_paths() { ... }  # produce list of paths usable by hsweep_scan_run
```

Wiring in `bin/heap-sweeper`:

- New flag `--container` sets `MODE="container"`.
- `_run_container_scan()` calls `hsweep_container_list_jvm`, builds path list, passes to `hsweep_scan_run`, and tags app via a side-channel (e.g., extend TSV with a 5th field for container origin, or override `hsweep_detect_app` result via env).

JVM heuristic candidates (combine for confidence):

- `docker inspect` `.Config.Cmd[0]` contains `java`
- `docker inspect` `.Config.Env` contains `JAVA_HOME=` or `JVM_OPTS=`
- Image name regex: `tomcat|jenkins|elasticsearch|kafka|cassandra|spring`

Files to touch / add:

- `lib/container.sh` (new)
- `bin/heap-sweeper` — `--container` arg + dispatcher
- `lib/detect.sh` — optional helper for container-aware tagging
- `tests/container.bats` (new — mock `docker` via PATH shim)
- `README.md`

## Out of scope

- Podman support (separate ticket)
- Kubernetes pod scanning (separate ticket; needs in-cluster RBAC)
- Running heap-sweeper *inside* a container (already works trivially via `docker run -v`)

## References

- ROADMAP.md section: `Platform & portability`
- Docker inspect format: https://docs.docker.com/engine/reference/commandline/inspect/
