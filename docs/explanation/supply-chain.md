# Supply chain

What is signed in a Zaslon release, how you check it, and what that does not protect against.

## What a release contains

| File | What it is |
|---|---|
| `zaslon_<version>_<os>_<arch>.tar.gz` or `.zip` | The binary, `LICENSE`, `NOTICE`, `THIRD_PARTY_NOTICES.md` and `README.md`. |
| `checksums.txt` | SHA-256 of every archive and of the installer script when one is released. |
| `checksums.txt.sigstore.json` | A cosign bundle: signature, short-lived certificate and transparency log entry for `checksums.txt`. |
| `*.sbom.json` | One SBOM per archive. |

The release workflow also publishes a build provenance attestation for every file listed in `checksums.txt`. Attestations live on GitHub, not in the release.

## Release order

A release is invisible until every check has passed.

1. release-please creates the release as a draft and the tag at once (`draft` and `force-tag-creation` in `release-please-config.json`). A draft does not count as the latest release, so `releases/latest` and the installer do not see it.
2. GoReleaser builds the archives, SBOMs, `checksums.txt` and its cosign bundle without touching the release (`release.disable` in `.goreleaser.yaml`). The workflow then uploads `checksums.txt`, its bundle and every file it lists to the draft with `gh release upload`, which finds the draft by its tag.
3. The attestation is created.
4. The verify job and the reproducibility job check the draft the way a user would.
5. The `publish` job, in the `release` environment, runs `gh release edit --draft=false`.

If an earlier step fails, the draft stays and nothing is published. The tag already exists, so the next release-please run does not cut the same version twice.

### Release rehearsal

`make release-rehearsal` (`scripts/release-rehearsal.sh`) builds the committed tree like a release, without signing or publishing, in the pinned GoReleaser image. It builds twice: once as root and once as another user with another working directory, home directory and fresh file times. It then compares the SHA-256 of every archive and of the rules bundle between the two builds, with the same comparison the reproducibility workflow uses. It also checks that `checksums.txt` lists the rules bundle, its SBOM and the installer, and that every file the release would upload exists. The rules bundle, the upload list and the comparison come from `scripts/release-assets.sh`, which the release workflows call too.

A passing rehearsal shows that the configuration is valid, that the build does not depend on the build user, path or checkout time, and that the asset set is complete. It cannot show what only a real run on GitHub meets: the approval of the `release` environment, how release-please and `gh` handle the draft, the keyless signature and the attestation with the workflow identity, and the publish step of a release that becomes immutable.

### Repositories without attestations

A user-owned private repository cannot create attestations (GitHub answers "Feature not available"). In that case step 3 fails and the release stays a draft, unless the repository variable `ALLOW_MISSING_ATTESTATION` is `true`. With the variable set, the workflow prints a warning that names the missing attestation, the verify job skips the attestation check with a warning, and the release is published with the signature and the checksums as the whole chain. Leave the variable unset in a public repository.

## What is signed and by whom

- The release workflow (`.github/workflows/release-please.yml`) runs in a GitHub deployment environment. A minor or major release runs in `release`, which the maintainer configures with a required reviewer, so a push to `main` alone does not produce a signed release. A patch release runs in `release-patch`, which has no reviewer, see [the release train](#the-release-train).
- GoReleaser builds the archives and cosign signs `checksums.txt` with a keyless certificate. The certificate names the workflow and the `main` branch, and the issuer is GitHub Actions. There is no long-lived signing key to steal.
- GitHub attests each archive: which repository, workflow and commit built it.
- After the build, a separate job downloads the published assets and runs the same checks you run below. A daily job repeats them for the latest release.
- A second workflow rebuilds the tag on a fresh runner and compares the SHA-256 of every archive with the release. Builds use `CGO_ENABLED=0`, `-trimpath`, and file times taken from the commit.

## The release train

The merge of `next` into `main` is the maintainer's go for a release. release-please then updates its release pull request and starts the full tier of `ci` on its head. When that run of `ci` succeeds, `.github/workflows/release-train.yml` runs. It also runs every Monday, for a release pull request that waited, and can be started by hand. It merges the open release-please pull request only when all of this holds:

- The pull request targets `main`, comes from a `release-please--` branch of this repository, carries the `autorelease: pending` label and changes only `CHANGELOG.md` and `.release-please-manifest.json`.
- The `gate` and `version-rule` checks of the full tier are green on its head. `release-please.yml` starts them there with `gh workflow run ci.yml`.
- `scripts/release-version-rule.sh release` passes on the head.
- A minor or major release also needs `eval/release-proof.json`, see [evaluation](../reference/evaluation.md#release-proof). The train never runs a held-out corpus.
- The last release tag is at least 20 hours old, so a promotion soon after a release waits for the next run instead of publishing a second version the same day.

The train merges with a merge commit of exactly the head it checked. A merge made with the default token starts no workflow, so the train then starts `release-please.yml` on `main` by hand, and that workflow builds, signs, attests, verifies, rebuilds and publishes as for any release. The signing identity is unchanged: the certificate names `release-please.yml` on `main`. Then `scripts/release-train.sh fast-forward` moves `next` to `main` when `next` is an ancestor of `main`. When it is not, or the push is refused, the train opens an issue and stops. It never forces. Every automatic release opens an issue labelled `release-train`.

Which environment a release runs in comes from the tag: `scripts/release-train.sh tag-bump` compares the new tag with the tag before it. Only a patch bump selects `release-patch`. Any other result, an unexpected tag name or a failed step selects `release`, so a mistake keeps the reviewer.

A scheduled run or a run after `ci` merges only when the repository variable `RELEASE_TRAIN_ENABLED` is `true`. Otherwise it is a dry run that writes its decision to the job summary. A manual run is a dry run unless `dry_run` is switched off.

What this changes in the threat model: a patch release no longer waits for a person. A malicious change that reaches `main` through a reviewed pull request and passes the full tier is released at the next train without a second look. Reviews of pull requests, the branch rules on `main` and `next` and the reproducible rebuild remain, and a minor release still has the reviewer.

### Settings the maintainer configures

The workflows cannot set these. Without them the train either does nothing or stops with an issue.

1. Create the environment `release-patch` (Settings, Environments): no required reviewers, deployment branches limited to `main`. Copy any environment variable or secret that `release` holds and the release jobs read. `ALLOW_MISSING_ATTESTATION` is a repository variable and needs no copy. Keep `release` with its required reviewer.
2. Let the merge through: the ruleset of `main` must allow a merge commit and must not require an approving review that `github-actions` cannot give. Either add GitHub Actions to the ruleset's bypass list for pull requests, or require only status checks (`gate`).
3. Let the train push `next`: add GitHub Actions to the bypass list of the ruleset that protects `next`, for pushes. Without it the push is refused and the train opens an issue.
4. Keep "Immutable releases" on. Settings, Actions, General: workflow permissions can stay read-only by default, each job asks for what it needs.
5. When the first dry run looks right, set the repository variable `RELEASE_TRAIN_ENABLED` to `true`. Run it first as a dry run here, then in the throwaway repository with the same settings, before the first real automatic release.

## Why updates are explicit

A guard that replaces itself from the network is a supply-chain target: whoever controls the update channel controls what every agent may do. So there is no automatic update and no background process, the hook never uses the network, and `zaslon update` is a command a person runs. The agent cannot run it, because the self-protection rules deny the `zaslon` CLI to the agent.

## What the installer and `zaslon update` check

`scripts/install.sh` and `zaslon update` run one chain with the same subjects, flags and identity, in this order:

1. The cosign signature of `checksums.txt` against `checksums.txt.sigstore.json`, with the identity of this repository's release workflow on `main` and the GitHub Actions issuer. The installer uses cosign 3 or newer from the path, or downloads a pinned cosign whose SHA-256 is in the script and checks it before it runs. `zaslon update` needs cosign 3 or newer on the path.
2. The SHA-256 of the archive against the signed `checksums.txt`.
3. The GitHub attestation of the archive with `gh attestation verify`, when `gh` is installed and logged in. Otherwise the result line says that this check was not run and why. A `gh` that runs and rejects the archive stops the install.

`--skip-attestation` skips step 3 only, and the warning names what is still verified. The installer finishes with one line that lists the checks that passed, for example `sha256 of the archive, cosign signature of checksums.txt, GitHub attestation of the archive`. `zaslon update` prints one line per check when it passes: a check mark for a passed check, `!` for the attestation when it was not run (with the reason), and a cross for a check that failed, after which the update stops.

To raise the pinned cosign, take the version and the four SHA-256 values from `cosign_checksums.txt` of the cosign release, change `COSIGN_VERSION` and `cosign_pinned_sha` in `scripts/install.sh` together, and run `bash tests/installer/test.sh`.

## Verify a release by hand

The commands are in [SECURITY.md](../../SECURITY.md#verifying-a-release). Run all three, in that order:

1. `cosign verify-blob` proves that `checksums.txt` was signed by our release workflow on `main`, as recorded in the public Sigstore log.
2. `shasum -a 256 -c --ignore-missing checksums.txt` (Linux: `sha256sum --check --ignore-missing checksums.txt`) proves your download is the file that was signed.
3. `gh attestation verify` with `--repo`, `--signer-workflow`, `--source-ref refs/heads/main` and `--deny-self-hosted-runners` proves that GitHub saw the archive built by that workflow in that repository. Without `--signer-workflow` any workflow in the repository would pass.

You can verify attestations offline: `gh attestation download` saves the bundle, and `gh attestation verify --bundle` with `--custom-trusted-root` reads it. When you use a bundle, the repository name is compared only with the name inside the certificate, so a renamed or reused repository is not detected.

Maintainers can also run `gh release verify <tag>` and `gh release verify-asset <tag> <file>`. They check GitHub's release attestation, which exists only for immutable releases, and say nothing about who built the files.

## What the chain proves

- The archive you hold is byte for byte one that our release workflow built from our repository, and the signature was logged publicly.
- Nobody replaced an asset after the build without breaking a check, unless they also control the workflow identity.
- Anyone can rebuild the tag and get the same archive bytes, or learn that they cannot.

## What it does not protect against

- **A compromised maintainer account or a malicious change that reaches `main`.** The release would be built by the real workflow and signed validly. Mitigations: a required reviewer on the `release` environment (patch releases skip it, see below), two-factor authentication with a hardware key, signed commits, branch and tag rules, and reviewed releases on a weekly train. The residual risk is a maintainer approving something bad, or a reviewer account that is also compromised.
- **A malicious dependency or build tool.** Provenance says where the build ran, not that the inputs were good. Dependencies are pinned and scanned, the reproducible rebuild catches tampering of the build machine but not of the source.
- **Reproducibility is checked, not proven.** The rebuild uses the same Go toolchain version and the same GoReleaser configuration. It runs on GitHub's infrastructure too, so it does not give an independent second builder.
- **SLSA level 3.** The attestation is made by a step inside the same workflow that runs the build, not by an isolated reusable workflow. GitHub documents this as SLSA build level 2. We do not claim level 3.
- **A user who skips verification.** Nothing forces the three commands. `zaslon update` and the installer verify the signature, the checksum and the attestation themselves.
- **Transparency log monitoring by you.** The log records what was signed, but someone has to watch it. Maintainers monitor our signing identity. Users usually do not.

## Platform signatures

macOS and Windows signatures are separate from the chain above. They tell the operating system who published a file, and the binaries are not signed this way. Binaries downloaded with `curl` carry no quarantine mark and run. A browser download of an unsigned binary is blocked by Gatekeeper until it is signed and notarised with an Apple Developer ID. Windows binaries are unsigned, so SmartScreen may warn.

## Report a problem

A supply chain problem in our releases counts as a vulnerability, see [SECURITY.md](../../SECURITY.md). The official channels are listed there.

## The rules bundle

Each release also carries `zaslon-rules_<version>.tar.gz`, built by `scripts/mkrules` and signed with its own cosign bundle. It is listed in `checksums.txt`, so the signature of `checksums.txt`, the provenance attestation and the reproducibility rebuild cover it like an archive. `zaslon rules update` checks it through the same code as `zaslon update`: the cosign signature of `checksums.txt`, the checksum of the bundle, then its attestation. See [rules bundles](rules-bundles.md).
