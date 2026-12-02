# Licensing

Zaslon is Apache-2.0. Third-party code and data keep their own notices, a generator writes them, and CI fails when they drift. `zaslon licenses` prints the notices of the binary.

## The project licence

Zaslon is licensed under the [Apache License 2.0](../../LICENSE). We chose it for three reasons: it is permissive, so anyone can build on a security tool without legal review; it is common in the Go ecosystem, so dependencies and users rarely conflict with it; and it carries an explicit patent grant from contributors, which MIT does not.

The root [NOTICE](../../NOTICE) file names the project and points to the third-party notices.

## What the patent grant covers

The Apache-2.0 patent licence covers our own contributions. MIT-licensed sources, such as the gitleaks rules, carry no express patent grant, and we do not claim to grant rights that we do not own. Data derived from an MIT source stays under its original notice, which is reproduced in `THIRD_PARTY_NOTICES.md`.

## Third-party notices

MIT and BSD require the copyright and permission notice to travel with copies and binary distributions. Apache-2.0 requires the NOTICE content. So every release archive holds `LICENSE`, `NOTICE`, `THIRD_PARTY_NOTICES.md` and `README.md`, and the same notices are embedded in the binary.

`THIRD_PARTY_NOTICES.md` is generated. Do not edit it by hand.

- **Go modules.** `go run ./scripts/notices` runs `go list -deps` for the released command on every release platform, reads the licence file of each linked module from the module cache, and matches the text against known templates (MIT, BSD-2-Clause, BSD-3-Clause, Apache-2.0, ISC, and MPL-2.0 as a case that needs review). A text that matches nothing fails the run.
- **Data that is not a Go module.** `scripts/notices/data-sources.yml` lists the vendored gitleaks configuration and any other adapted data: source, tag or commit, licence, copyright, what was taken, where it lives and whether it was changed. The generator checks that the listed files and the licence text exist.
- **Allow-list.** Only MIT, BSD-2-Clause, BSD-3-Clause, Apache-2.0 and ISC pass. The list is in `scripts/notices/config.yml`. Copyleft and source-available licences (GPL, AGPL, LGPL, SSPL, EUPL, PolyForm, Business Source, Commons Clause) are refused by name, and the configuration loader rejects an allow-list that names one.
- **Output.** The generator sorts everything and writes no timestamps, so the output is reproducible. It writes the root file and the copy under `internal/notices/` that the binary embeds. `go run ./scripts/notices --check` fails when either file is stale, and a test fails when the copy and the root file differ. CI runs both in the `notices` job.

To add a dependency or adapted data, add the entry first, run the generator and commit the regenerated files. A new module with an unknown or disallowed licence stops the build until a maintainer decides.

## Clean-room rule

Rules and data may be taken only from projects under a permissive licence, and only with their notice. Code and data from AGPL, GPL, SSPL, PolyForm, unlicensed or rider-licensed projects are never copied or translated into this repository. Their behaviour and public documentation may inform what a detector should do. Ideas are free, text is not. The full policy is the header of `THIRD_PARTY_NOTICES.md`.

## Development tools are not in the release

Linters, the formatter, the vulnerability scanner, the prose linter, the spell checker, the link checker, GoReleaser and cosign run on a developer machine or in CI. They are not part of the binary or the archives, so they need no notice and do not appear in the notices. The same holds for the TOML library that the rule generator uses: no package of the binary imports it.

## Contributions

Contributions are accepted under the [Developer Certificate of Origin](https://developercertificate.org/): sign off your commits with `git commit -s`. There is no CLA. See [CONTRIBUTING.md](../../CONTRIBUTING.md).
