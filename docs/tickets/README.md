# heap-sweeper tickets

Backlog of enhancement work for `heap-sweeper`. Generated from [`../../ROADMAP.md`](../../ROADMAP.md). Each ticket is a self-contained unit of work with background, acceptance criteria, implementation notes, and file references.

## Index

| ID  | Title                          | Category         | Priority | Complexity | Status | Depends |
|-----|--------------------------------|------------------|----------|------------|--------|---------|
| 001 | Windows support                | Platform         | Medium   | XL         | Open   | —       |
| 002 | BSD/FreeBSD compatibility      | Platform         | Low      | M          | Open   | —       |
| 003 | Container/Docker scan mode     | Platform         | Low      | L          | Open   | —       |
| 004 | `.hprof` content validation    | Detection        | Medium   | S          | Open   | —       |
| 005 | More app-origin detection      | Detection        | High     | S          | Open   | —       |
| 006 | JVM version detection          | Detection        | Low      | M          | Open   | —       |
| 007 | Quick stats mode (`--stats`)   | Analysis         | Medium   | S          | Open   | —       |
| 008 | Open dump in analyzer          | Analysis         | Medium   | M          | Open   | #006    |
| 009 | Compress instead of delete     | Analysis         | High     | M          | Open   | —       |
| 010 | Undo last delete               | UX               | High     | M          | Open   | #011    |
| 011 | Trash vs hard delete           | UX               | High     | M          | Open   | —       |
| 012 | Schedule dry-run preview       | UX               | Medium   | S          | Open   | —       |
| 013 | TUI themes / color schemes     | UX               | Low      | S          | Open   | —       |
| 014 | Internationalization (i18n)    | UX               | Low      | L          | Open   | —       |
| 015 | Email digest                   | Notifications    | Medium   | M          | Open   | —       |
| 016 | Slack / generic webhook        | Notifications    | Medium   | M          | Open   | —       |
| 017 | macOS Focus / DND awareness    | Notifications    | Low      | S          | Open   | —       |
| 018 | Homebrew tap                   | Distribution     | High     | M          | Open   | #020    |
| 019 | APT / RPM packages             | Distribution     | Medium   | L          | Open   | #020    |
| 020 | Automated GitHub Releases      | Distribution     | High     | M          | Open   | —       |
| 021 | `curl \| bash` install         | Distribution     | Medium   | S          | Open   | #020    |
| 022 | Coverage report in CI          | Quality          | Medium   | M          | Open   | —       |
| 023 | Mutation testing               | Quality          | Low      | M          | Open   | —       |
| 024 | Performance benchmarks         | Quality          | Medium   | M          | Open   | —       |
| 025 | Signed releases (GPG)          | Quality          | Medium   | M          | Open   | #020    |
| 026 | `dump-sweeper` generalization  | Generalization   | Low      | XL         | Open   | #005, #011, #020 |

## How to work a ticket

1. **Pick one** in `Open` status with no unresolved `Depends`.
   - Tip: filter by Priority=High first, then High+Medium with Complexity=S/M for quick wins.
2. **Claim it** by editing the ticket file: change `Status` to `In Progress` and add your name next to the status (or open a branch named `ticket/NNN-short-slug`).
3. **Read the dependencies.** Anything in `Depends on` should be `Done` first; otherwise expect scope creep.
4. **Implement** following the acceptance criteria as a checklist. Tick them as you go.
5. **Tests + CI.** Most tickets require new bats tests and a green CI run.
6. **Open a PR** linking the ticket (`Closes #NNN` is a fine convention even pre-GitHub).
7. **Update this index** when status changes (`Open` → `In Progress` → `Done`).

## Suggested execution order

A reasonable first wave of work (High priority + manageable complexity, dependency-respecting):

1. **#005** More app detection — additive, fast, immediate user value.
2. **#020** Automated GitHub Releases — unblocks 4 other tickets.
3. **#011** Trash vs hard delete — safety upgrade; unblocks `#010`.
4. **#010** Undo last delete — safety net.
5. **#009** Compression — non-destructive cleanup mode.
6. **#018** Homebrew tap — distribution win once `#020` exists.

A second wave focuses on the safety + analysis quality of life:

7. **#004** Content validation — quick win.
8. **#007** Quick stats mode — analyst-friendly summary.
9. **#012** Schedule preview — UX polish.
10. **#022** Coverage report — quality gate.

Lower-priority work (`#001`, `#014`, `#024`, `#026`) is larger in scope and can be picked up once the project has more momentum.

## Categories

- **Platform & portability** (#001–#003) — broaden where the tool runs.
- **Detection & categorization** (#004–#006) — make scan results more meaningful.
- **Analysis** (#007–#009) — surface signal without destroying data.
- **UX** (#010–#014) — safety, ergonomics, and inclusivity.
- **Notifications** (#015–#017) — beyond a single user's desktop.
- **Distribution** (#018–#021) — make installation trivial.
- **Quality** (#022–#025) — confidence and supply-chain trust.
- **Generalization** (#026) — long-horizon architecture decision.
