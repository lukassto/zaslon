# 0006: Updates are explicit, never automatic

Status: accepted, 2026-12-01.

## Context

A guard that replaces itself from the network is a supply-chain target: whoever controls the update channel controls what every agent is allowed to do. The hook also runs on every tool call and must not use the network. Users still want to learn about fixes, especially security fixes.

## Decision

- There is no automatic update and no background process.
- `zaslon update` is a command a person runs. It fetches the release, verifies the cosign signature of the checksums file, the checksum and, when `gh` is available, the build provenance attestation, shows the changelog, and replaces the binary atomically. Package managers keep their own upgrade path.
- Knowing that a newer version exists is opt-in. `zaslon doctor` can check when a person runs it. A reminder on the start screen of an interactive terminal is a setting, off by default. The hook never checks. There is no telemetry and no counter.
- The agent may not run `update`, `config`, `init` or `uninstall`. The default policy denies them, because otherwise an agent could replace or disable its own guard.
- Settings live in a config file that is itself a protected path.

## Consequences

- Users can be on an old version without a nudge. Security fixes are announced in the changelog and the release notes, and `doctor` reports the gap when asked.
- Update code is a network client with signature verification. It stays out of the hook path and gets its own tests.
