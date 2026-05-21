# #019 — APT / RPM packages

| | |
|---|---|
| **Category** | Distribution |
| **Priority** | Medium |
| **Complexity** | L |
| **Status** | Open |
| **Depends on** | `#020` (automated GitHub Releases — package metadata references release tarballs / shas) |
| **Blocks** | — |

## Background

Linux users on Debian/Ubuntu, Fedora/RHEL, and openSUSE expect `apt install` / `dnf install`. Maintaining `.deb` and `.rpm` packages — even if hosted on GitHub Releases rather than official distro repos — lowers the install friction enormously.

ROADMAP entry: *"Linux distros."*

## Goals

- `heap-sweeper_<ver>_all.deb` and `heap-sweeper-<ver>-1.noarch.rpm` artifacts on every GitHub release
- Optional one-shot PPA / COPR / OBS repos so users can `apt-add-repository` / `dnf copr enable`
- Package metadata declares optional recommends (libnotify, terminal-notifier — N/A on Linux)

## Acceptance criteria

- [ ] `packaging/debian/` directory with `control`, `postinst`, `prerm`, `copyright`, `changelog`
- [ ] `packaging/rpm/heap-sweeper.spec` builds a noarch rpm
- [ ] CI `release.yml` builds both formats on tag push
- [ ] Both packages install:
  - `/usr/bin/heap-sweeper` (entry point)
  - `/usr/lib/heap-sweeper/lib/*.sh`
  - `/usr/share/heap-sweeper/share/*`
- [ ] Recommends/Suggests declare `libnotify-bin`, `trash-cli`
- [ ] `lintian` (deb) and `rpmlint` (rpm) pass in CI
- [ ] README adds Debian/Ubuntu + Fedora install sections
- [ ] Optional: COPR repo created for Fedora; PPA created for Ubuntu

## Implementation notes

Layout convention for installed package:

```
/usr/bin/heap-sweeper                  # entry symlink → /usr/lib/heap-sweeper/bin/heap-sweeper
/usr/lib/heap-sweeper/bin/heap-sweeper
/usr/lib/heap-sweeper/lib/*.sh
/usr/share/heap-sweeper/share/*
/usr/share/doc/heap-sweeper/{README.md,ROADMAP.md,LICENSE}
/usr/share/man/man1/heap-sweeper.1     # if/when manpage exists
```

This requires `bin/heap-sweeper` to resolve `lib/` relative to `$0` correctly (it already does via symlink-following code), but verify behavior when installed under `/usr/lib/heap-sweeper`.

Build approach: GitHub Actions matrix job with `ubuntu-latest` running `debuild` / `fpm`. `fpm` (`brew install fpm` / `gem install fpm`) is the pragmatic tool — generates both `.deb` and `.rpm` from a single source layout.

Files to touch / add:

- `packaging/debian/*` (new)
- `packaging/rpm/heap-sweeper.spec` (new)
- `packaging/build.sh` (new) — invoked by CI
- `.github/workflows/release.yml` — extends `#020` with deb/rpm jobs
- `bin/heap-sweeper` — confirm `lib/` resolution works under `/usr/lib`
- `README.md`

## Out of scope

- Official Debian/Ubuntu/Fedora repo inclusion (sponsorship process; out of scope until project matures)
- Arch Linux PKGBUILD (would be welcomed via community contribution; separate ticket)
- Snap / Flatpak (way too heavy for a bash script)

## References

- ROADMAP.md section: `Distribution`
- fpm: https://github.com/jordansissel/fpm
- COPR: https://copr.fedorainfracloud.org/
- Related: `#020` (release pipeline foundation)
