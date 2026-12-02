# Rules bundles

A rules bundle updates the built-in rules without a new binary. Rule fixes and new patterns reach you as soon as a release exists, and the program that runs in your hook stays the one you installed.

## What is in a bundle

Every release carries `zaslon-rules_<version>.tar.gz` with the YAML of the built-in packs, the shared lists, the access data and `manifest.json`. The manifest holds:

- `bundle_version`, the release the rules come from.
- `schema`, the version of the rule format. A binary reads bundles up to its own schema and refuses a higher one with a message that points to `zaslon update`.
- `min_binary` and optionally `max_binary`, the binary versions that may use the bundle.
- the SHA-256 of every file. A file that is missing, unlisted or changed refuses the bundle.

A bundle is text that the loader reads as data. It has no code, no scripts and no keys the loader does not know, and it cannot add a pack the binary lacks. A new pack, a new rule kind or a new rule field needs a binary release and raises `schema` or `min_binary`. The defaults and settings of the engine stay with the binary.

## How it is trusted

The release workflow builds the bundle from the same sources as the binaries, signs it with cosign (keyless, the identity of the release workflow) and lists it in `checksums.txt`. The signature of `checksums.txt`, the build provenance attestation and the SBOM flow cover the bundle like an archive. `zaslon rules update` runs the same chain as [`zaslon update`](../reference/cli.md#update), through the same code: the cosign signature of `checksums.txt` first (`checksums.txt.sigstore.json`, with the identity of the release workflow), then the SHA-256 of the bundle against `checksums.txt`, then the build provenance attestation of the bundle with `gh`. A missing signature bundle, a wrong signature or identity, a wrong hash, a bundle that `checksums.txt` does not list, or a `gh` that runs and rejects the bundle refuses the update. There is no flag that skips any step.

## How it layers

The order, lowest first, is the built-in rules, the installed bundle, your user policy, the project policy, the managed settings. A pack of the bundle replaces the built-in pack of the same name. Your policy files apply on top as before, and a project policy can still only ask or deny. The managed file keeps its power over every other layer.

The packs `selfprotect`, `canary` and `failclosed` guard Zaslon itself. A bundle may make them stricter and never weaker: every built-in rule must stay with the same or a higher verdict, locked rules stay locked, and a new rule may not allow. The install also judges the examples of the built-in guard rules with both rule sets and refuses a bundle that judges any of them less strictly.

## What you see before it installs

`zaslon rules update` runs the examples of all rules through the old and the new rule set, and prints how many inputs go from `ask` to `deny`, `deny` to `ask`, `allow` to `ask` and `ask` to `allow`. A bundle that only tightens needs one yes on the terminal. A bundle that makes any input less strict needs the yes and the possession factor. The bundle is stored in the state directory under `rules/`, the previous one is kept, and `zaslon rules rollback` swaps them. After the install the engine is built from the stored bundle and every example runs. A failure removes the bundle again.

## The hook

The hook never downloads anything. On start it reads the stored bundle, checks it against the hash recorded at install and against its own version, and builds the rules. Reading a bundle parses YAML, which the compiled built-in rules avoid: expect a few milliseconds more per hook call, measured by `BenchmarkBundleLoad` in `internal/policy`. A bundle that does not load, does not fit the binary or does not build leaves the built-in rules in force, and every verdict then carries a note that says so. `zaslon doctor` shows the installed version and its age. It shows a newer bundle only after `zaslon rules update --check` has recorded one.
