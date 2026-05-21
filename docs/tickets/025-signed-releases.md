# #025 — Signed releases (GPG)

| | |
|---|---|
| **Category** | Quality |
| **Priority** | Medium |
| **Complexity** | M |
| **Status** | Open |
| **Depends on** | `#020` (automated releases) |
| **Blocks** | — |

## Background

`#020` ships sha256 checksums, which protect against in-transit corruption but not against a compromised release host. GPG signatures on release artifacts let users verify provenance using a published maintainer key. Standard practice for security-conscious distribution channels.

ROADMAP entry: *"for distribution."*

## Goals

- Each release artifact accompanied by a `.asc` detached GPG signature
- Maintainer public key published on a stable URL (GitHub profile + keys.openpgp.org)
- Install scripts verify signature before extracting (if `gpg` is available)
- Documented verification steps for end users

## Acceptance criteria

- [ ] CI release job has access to a GPG private key (stored as encrypted GitHub secret)
- [ ] `release.yml` produces `heap-sweeper-<ver>.tar.gz.asc` alongside the tarball
- [ ] Public key published at:
  - https://github.com/<maintainer>.gpg
  - keys.openpgp.org
- [ ] `scripts/install-remote.sh` (from `#021`) gains optional `--verify` flag that runs `gpg --verify`
- [ ] Homebrew formula (`#018`) optionally references the `.asc` for `brew install --verify-signature` workflow
- [ ] Verification documented in README and on the GitHub Releases page template

## Implementation notes

Key management: maintainer generates an ed25519 GPG key dedicated to this project (don't use a personal everyday key — limit blast radius). Export the private key in armored form, base64-encode, store as GitHub Actions secret `RELEASE_GPG_KEY`. Workflow imports it before signing, then deletes it from the keyring after.

```yaml
- name: Import signing key
  env:
    GPG_KEY: ${{ secrets.RELEASE_GPG_KEY }}
  run: |
    echo "$GPG_KEY" | base64 -d | gpg --batch --import

- name: Sign artifacts
  run: |
    gpg --batch --yes --armor --detach-sign \
        --output dist/heap-sweeper-${VERSION}.tar.gz.asc \
        dist/heap-sweeper-${VERSION}.tar.gz
```

Key rotation playbook lives in `docs/SECURITY.md` (new): how to rotate, how to revoke, how to publish a new fingerprint.

Files to touch / add:

- `.github/workflows/release.yml` — add sign step
- `scripts/install-remote.sh` — `--verify` option
- `docs/SECURITY.md` (new) — key fingerprint, rotation policy
- `README.md` — verification instructions

## Out of scope

- Sigstore / cosign (different toolchain — could be follow-up)
- Hardware-backed signing (HSM / YubiKey) for individual maintainer machines; CI uses ephemeral keys
- Reproducible builds (separate ticket if desired)

## References

- ROADMAP.md section: `Quality`
- Reproducible Builds: https://reproducible-builds.org/
- keys.openpgp.org: https://keys.openpgp.org/
- Related: `#020` (parent pipeline), `#021` (verification step), `#018` (Homebrew can verify)
