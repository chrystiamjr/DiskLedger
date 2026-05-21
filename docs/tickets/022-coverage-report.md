# #022 — Coverage report in CI

| | |
|---|---|
| **Category** | Quality |
| **Priority** | Medium |
| **Complexity** | M |
| **Status** | Open |
| **Depends on** | — |
| **Blocks** | — |

## Background

We run bats tests in CI but don't measure coverage. As the library grows, blind spots accumulate. `kcov` produces line-coverage reports for bash; `bashcov` is an alternative (Ruby-based). Adding a coverage job + Codecov upload gives us a measurable quality target.

ROADMAP entry: *"`kcov` or `bashcov` in CI."*

## Goals

- Each push produces a coverage report
- Report uploaded to Codecov (or stored as CI artifact)
- Initial baseline + a minimum threshold gate (start lenient, ratchet up)

## Acceptance criteria

- [ ] New CI job `coverage` runs on Ubuntu using `kcov` (faster, official bats integration)
- [ ] Coverage data uploaded to Codecov via `codecov/codecov-action`
- [ ] README badge added (Codecov shield)
- [ ] Threshold: initial baseline measured; CI fails if coverage drops > 2pp below baseline
- [ ] `tests/helpers.bash` documented with coverage-friendly patterns (avoid subshell loops, etc.)

## Implementation notes

`kcov` integration with bats:

```yaml
- name: Install kcov
  run: sudo apt-get install -y kcov

- name: Run bats with coverage
  run: |
    mkdir -p coverage
    kcov --include-path=bin,lib coverage/ bats tests/

- name: Upload to Codecov
  uses: codecov/codecov-action@v4
  with:
    files: coverage/cov.xml
```

`kcov` produces a Cobertura XML in `coverage/<test>/cov.xml` that Codecov groks directly.

Coverage gate: store baseline in repo (`coverage-baseline.txt`), check current % against it in CI:

```bash
baseline="$(cat coverage-baseline.txt)"
current="$(jq '.percent_covered' coverage/heap-sweeper/coverage.json)"
diff="$(awk "BEGIN{print $current - $baseline}")"
awk "BEGIN{exit !($diff >= -2)}" || { echo "coverage drop > 2pp"; exit 1; }
```

Files to touch:

- `.github/workflows/ci.yml` — new coverage job
- `coverage-baseline.txt` (new) — checked-in baseline percentage
- `README.md` — badge
- `tests/helpers.bash` — review for kcov compatibility

## Out of scope

- 100% coverage requirement (unreasonable for bash IPC / TUI code)
- Branch coverage (kcov is line-only by default)
- Coverage on PowerShell port (if `#001` lands, separate config)

## References

- ROADMAP.md section: `Quality`
- kcov: https://github.com/SimonKagstrom/kcov
- bashcov: https://github.com/infertux/bashcov
- Codecov action: https://github.com/codecov/codecov-action
