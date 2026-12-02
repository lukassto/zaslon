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
- PRs are squash-merged. The PR title becomes the commit message, so it must follow the format. CI checks it.
- Sign off your commits (`git commit -s`). We use the Developer Certificate of Origin, no CLA.
- Releases ride a weekly train, see [ADR 0004](docs/adr/0004-release-train.md). Your commit type decides the version bump.

## Checks

`make check` runs what CI runs: gofumpt, `go vet`, golangci-lint, tests with the race detector and the prose lint (needs [Vale](https://vale.sh/docs/install)). `make fuzz` lets the fuzzer search for new inputs. Linters are pinned in `tools/go.mod`, so everyone uses the same versions.

## Checks in containers

Docker is enough for these, nothing else has to be installed. `make docs-docker` runs the prose lint (Vale) and `make links-docker` the offline link check, both with images pinned by digest and the repository mounted read-only. `make e2e-docker` builds a Linux binary and runs `init`, `doctor` and `uninstall` on a pty in a throwaway container with a clean home directory. CI runs the last one as the job `e2e-docker`.

## Rules and tests

- Every rule needs golden cases: a match, a no-match and a benign twin.
- Found a bypass? Open a "Bypass report" issue or a PR adding it to the corpus. Bypasses we cannot fix are welcome too, they go on the "what we do not stop" page.
- Keep the hot path free of network code and never log matched secret text.
- Comments are code: keep them true and update them with the change. Explain why, not what.

## Security issues

Do not open a public issue for vulnerabilities in Zaslon itself. See [SECURITY.md](SECURITY.md).
