# Contributing

Thanks for helping. Zaslon is a security tool, so small and well tested changes are preferred.

## Setup

```sh
go version        # Go 1.27 or newer
make check
pre-commit install    # or: prek install
```

## Commits and pull requests

- Use [Conventional Commits](https://www.conventionalcommits.org/): `feat`, `fix`, `docs`, `test`, `refactor`, `perf`, `build`, `ci`, `chore`. Mark breaking changes with `!`.
- Open pull requests against `next` and fill in every section of the template: summary, why, what changed, how it was tested, screenshots or output, breaking changes and migration, checklist. An empty section says "None". They are squash-merged, and the PR title becomes the commit message, so it must follow the format. CI checks it. Maintainers promote `next` to `main`.
- Your commit type decides the version bump of the next release.

## Checks

`make check` runs what CI runs: gofumpt, `go vet`, golangci-lint, tests with the race detector and the prose lint (needs [Vale](https://vale.sh/docs/install)). `make fuzz` lets the fuzzer search for new inputs. Linters are pinned in `tools/go.mod`, so everyone uses the same versions.

Every line a pull request adds or changes must also meet the stricter limits in `.golangci.strict.yml` (function length, complexity, layering, no globals). CI checks this in the `lint` job, and `make lint-strict-diff` runs the same check against `origin/next`. The promotion of `next` to `main` skips it, because every line it brings was checked in its own pull request into `next`. Code you do not touch is not reported.

## Checks in containers

Docker is enough for these, nothing else has to be installed. `make docs-docker` runs the prose lint (Vale) and `make links-docker` the offline link check, both with images pinned by digest and the repository mounted read-only. `make e2e-docker` builds a Linux binary and runs `init`, `doctor` and `uninstall` on a pty in a throwaway container with a clean home directory. CI runs the last one as the job `e2e-docker`.

The images of these checks, the installer tests, the release rehearsal and the evaluation are pinned in `scripts/images.env`. Anonymous pulls from shared CI runners hit the Docker Hub rate limit, so they come from `ghcr.io` where the project publishes there, and Docker Hub official images through `mirror.gcr.io`, a cache of Docker Hub. The digest fixes the content.

## Release changes

A change to the release files (`.goreleaser.yaml`, the release-please files, the release, reproducibility and verify workflows, `scripts/mkrules` or `scripts/release-*.sh`) can only fail for real when a release runs. Run `make release-rehearsal` before you push such a change: it builds the release twice in a pinned GoReleaser container and needs only Docker. CI runs the same rehearsal on every pull request that touches these files and on its weekly and manual runs, and the `gate` check requires it. What it proves is described in [supply chain](docs/explanation/supply-chain.md#release-rehearsal).

A minor release needs at least three `feat` commits since the last release, otherwise it is a patch. The job `version-rule` checks this on pull requests into `main` and on manual runs, with `scripts/release-version-rule.sh`. When it fails, release a patch: an empty commit whose squash message ends with the footer line `Release-As: x.y.z`, merged into `next`. The footer must be a line of its own: GitHub builds the squash message from the pull request description, so pass the message with `gh pr merge --squash --body`. On a pull request into `main` the rule then judges that version instead of the bump the commit types would give.

## Rules and tests

- Every rule needs golden cases: a match, a no-match and a benign twin.
- Found a bypass? Open a "Bypass report" issue or a PR adding it to the corpus. Bypasses we cannot fix are welcome too, they go on the "what we do not stop" page.
- Keep the hot path free of network code and never log matched secret text.
- Comments are code: keep them true and update them with the change. Explain why, not what.

## Security issues

Do not open a public issue for vulnerabilities in Zaslon itself. See [SECURITY.md](SECURITY.md).
