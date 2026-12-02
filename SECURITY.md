# Security policy

## Reporting a vulnerability

Please use the private vulnerability reporting feature of the repository (Security tab, "Report a vulnerability"). Do not open a public issue.

We aim to acknowledge reports within 3 working days and to give a first assessment within 10.

## What counts

- A way for an agent or injected content to make Zaslon allow what its policy says to ask or deny.
- A way to disable, edit or bypass the guard from inside an agent session.
- A secret leaking through Zaslon's own output, logs or audit trail.
- A supply chain problem in our releases.

Plain bypasses of a single rule (a new obfuscation) are not secrets: please send them as a "Bypass report" issue so they end up in the public corpus, unless the rule protects a currently unfixable path, then use private reporting.

## Official channels

Zaslon is published only here. Anything else is not from us, even if it uses the name.

- Source and releases: `https://github.com/lukassto/zaslon` (placeholder, replaced at publication).
- Package names we hold: listed in the README once they exist.

We never ask for a token, a password or a private key. Release assets are signed, see below. If a binary from another place claims to be Zaslon, do not run it and tell us through private reporting.

## Verifying a release

Replace `lukassto/zaslon` and the tag, then run, in an empty directory:

```sh
gh release download v0.1.1 --repo lukassto/zaslon

# 1. The signature on the checksum file, made by our release workflow.
cosign verify-blob checksums.txt \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity "https://github.com/lukassto/zaslon/.github/workflows/release-please.yml@refs/heads/main" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com

# 2. The files match the signed checksums (Linux: sha256sum --check --ignore-missing).
shasum -a 256 -c --ignore-missing checksums.txt

# 3. The build provenance attestation of the archive you use.
gh attestation verify zaslon_0.1.1_linux_amd64.tar.gz \
  --repo lukassto/zaslon \
  --signer-workflow lukassto/zaslon/.github/workflows/release-please.yml \
  --source-ref refs/heads/main \
  --deny-self-hosted-runners
```

`scripts/install.sh` and `zaslon update` run these three checks in this order and print which of them passed. What this proves and what it does not is in [supply chain](docs/explanation/supply-chain.md).

## What we do not claim

Zaslon reduces risk, it is not a sandbox. See [docs/explanation/what-we-do-not-stop.md](docs/explanation/what-we-do-not-stop.md).

## Supported versions

Pre-1.0: only the latest release.
