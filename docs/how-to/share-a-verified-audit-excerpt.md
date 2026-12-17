# Share a verified audit excerpt

Sometimes someone else needs to see part of your audit log: a security team, an auditor, a colleague who asks what an agent did on Tuesday. A copy of the lines proves nothing, because anyone can edit a text file. A verified bundle is a single file that the other person can check offline, without your log, and that fails the check when any byte of it changed. This page shows how to make one and how to check one. The format and its limits are explained below, and the commands are in the [CLI reference](../reference/cli.md#verified-bundles-export-and-verify-export).

## Before you start

- Make an [anchor](../reference/cli.md#anchor) that is newer than the entries you want to share. An excerpt is only as strong as the checkpoint behind it, and the export refuses to run without one. For the signature to mean something, run [`audit keygen`](../reference/cli.md#keygen) first and anchor to the managed directory, so that the agent cannot rewrite the anchors.
- Check that the log itself is intact with `zaslon audit verify --anchor FILE`. The export stops on a broken chain.

## Write the bundle

```sh
zaslon audit export --since 2026-12-01 --until 2026-12-08 --verdict deny --out denials.json
```

The filters are the ones of `audit show`. The bundle carries every matching entry, and the commitments to the entries in between and up to the anchor. Send `denials.json`, and your public key `audit-key.pub` over a second channel, such as a message or a call, so that the receiver does not take the key from the same file.

In the dashboard, the Activity page offers Verified bundle next to the CSV and JSONL exports. It uses the filters and the range that the page shows, and it needs an anchor in the managed directory as well.

## Check a bundle

```sh
zaslon audit verify-export --pubkey audit-key.pub denials.json
```

The command prints how many entries it shows, where they sat in the chain, the time of the anchor and who signed it, and ends with `status: ok`. Any other result exits with 1 and says what is wrong. Without `--pubkey` the command still checks the signature, but only against the key the file names, and says so.

## What a verified bundle shows

- Every shown entry is, byte for byte, what the log stored, and it stood at the position the bundle states.
- No entry between the first shown one and the anchor was removed, added, reordered or changed. The entries that were not selected are in the bundle as commitments: enough to compute their hashes, not their content.
- The anchor, made at the time it states, counts that many entries and has that head hash. With a pinned key, the holder of the key made it.

## What it does not show

- It does not show that the selection is complete or honest. The sender chose the filter, and a commitment says only that some entry sat there. If the sender hid a denial, the bundle cannot tell you.
- It says nothing about entries before the first shown one or after the anchor.
- It does not show that the log was untouched before the anchor was made. Anyone who could rewrite the log and then made the anchor would get a valid bundle. This is the limit of every [anchor](../explanation/threat-model.md#rewriting-the-audit-log).
- With the signing key in a file instead of the keychain, a process of the same user could have signed too. `audit keygen` says which store it used.
- A commitment reveals the last bytes of the entry that it stands for, less than 70 bytes before the previous hash: trailing fields such as the version of Zaslon and, for a long preview, the end of the preview. It never reveals the start of the entry, which holds the time, the tool, the verdict and the rule. Do not use a bundle to hide the content of an entry from a reader who must not see even its last fields.
- The digest and the manifest (the filters, the export time, the counts) catch accidents. Anyone can recompute the digest, and the filters are the sender's words.

## How it is built

A bundle is one JSON object: a format name and version, a manifest, one anchor and the records. The reader accepts exactly one spelling of every bundle, so there is no byte that can change unnoticed, and it refuses a version it does not know instead of guessing. A single file is simpler to send than a directory, can be signed or hashed by other tools as a whole, and downloads from the dashboard in one request.

The proof reuses the chain and the anchors as they are. Each entry's hash covers the previous hash, so the shown entries and the commitments between them form one unbroken run up to the head hash that the anchor states. A commitment is the state of SHA-256 after the whole blocks of an entry's canonical text up to its previous hash, and the few bytes after them: resuming the hash from it needs the previous hash and gives the entry's hash, and nothing else.
