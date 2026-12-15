# Check the audit log

Verify the hash chain of the audit log, write anchors, and see what an edited log and a cut log look like.

Every hook call writes an entry to a hash-chained log. Each entry holds the hash of the one before it, so a changed entry breaks the chain from that point. A chain that someone rewrites as a whole still verifies, which is why anchors exist: checkpoints that you store somewhere the agent cannot write. The reasoning is in the [threat model](../explanation/threat-model.md#rewriting-the-audit-log).

## Before you start

You need `zaslon-tutorial/project` with the scratch `HOME` ([step 1 of the first tutorial](first-ask.md#1-make-a-scratch-home-and-project)) and `../fakehost.sh`. The earlier tutorials left many entries. To keep the numbers small, this tutorial starts a new log.

`zaslon audit anchor` asks for a yes on the terminal and refuses in an agent session. Run it yourself in a terminal.

The commands that read the log work on a copy with `--file`, so the tampering below never touches your real log.

## 1. Start a new log

```sh
STATE="$(dirname "$(zaslon config path)")/state"
mv "$STATE/audit.jsonl" audit-old.jsonl
```

The next hook call creates `audit.jsonl` and starts a new chain.

## 2. Make three entries

```sh
../fakehost.sh pre toolu_v1 "ls -la"
../fakehost.sh pre toolu_v2 "redis-cli FLUSHALL" >/dev/null
../fakehost.sh pre toolu_v3 "git push --force origin main" >/dev/null
zaslon audit show
```

```text
2026-12-09T20:39:03.814359Z pre allow default.allow Bash 2a97516c354b68848cdbd8f54a226a0a
2026-12-09T20:39:03.833059Z pre ask database.redis-flush Bash 2a97516c354b68848cdbd8f54a226a0a
2026-12-09T20:39:03.862137Z pre deny git.force-push-protected Bash 2a97516c354b68848cdbd8f54a226a0a
```

An allow, an ask and a deny. `audit show` also takes `--rule`, `--verdict`, `--tool`, `--since` and `--session` to filter, see the [CLI reference](../reference/cli.md#show-stats-and-export).

## 3. Verify the chain

```sh
zaslon audit verify
```

```text
file: /path/to/zaslon-tutorial/home/Library/Application Support/zaslon/state/audit.jsonl
entries: 3
status: ok
last_hash: 77e4e47d276dc19fac3813c061a92b6fe560736a3c2890b6f8ec4773d5d14a40
Store the last hash somewhere the agent cannot write. A chain that can be rewritten as a whole proves little without a hash kept elsewhere.
```

`verify` walks every entry and every link and prints the entry count and the last hash. The exit code is 0 when the chain is intact and 1 otherwise. The directory of the log depends on your operating system.

## 4. Write an anchor

An anchor is a checkpoint: the entry count, the head hash, the time and the hash of the previous anchor. `--to-file` appends it to a file. This tutorial uses `--no-sign` so that nothing is written to a keychain. A signed anchor needs `zaslon audit keygen` first, see [signing and where to store anchors](#signing-and-where-to-store-anchors).

```sh
zaslon audit anchor --to-file anchors.jsonl --no-sign
```

```text
zaslon audit anchor writes a checkpoint of the audit log to where you point it. Type y to continue:
y
{"v":1,"time":"2026-12-09T20:39:05.909489Z","count":3,"head":"77e4e47d276dc19fac3813c061a92b6fe560736a3c2890b6f8ec4773d5d14a40","prev":"0000000000000000000000000000000000000000000000000000000000000000","hash":"e8402c7ddf9ab2b51e220dbd6d9fc1970023928e746f8a6ef96509ff051e9907"}
```

The anchor is always printed, so you can store it by hand as well. `prev` is all zeros because this is the first anchor. Check the log against it:

```sh
zaslon audit verify --anchor anchors.jsonl
```

```text
file: /path/to/zaslon-tutorial/home/Library/Application Support/zaslon/state/audit.jsonl
entries: 3
zaslon: no public key is pinned, so signatures were checked against the key each anchor names. Pin one with --pubkey or by putting audit-key.pub into the managed directory.
anchor: ok, 1 anchors checked, 0 signed, the newest covers 3 entries
status: ok
last_hash: 77e4e47d276dc19fac3813c061a92b6fe560736a3c2890b6f8ec4773d5d14a40
Store the last hash somewhere the agent cannot write. A chain that can be rewritten as a whole proves little without a hash kept elsewhere.
```

With an anchor file, every anchor must follow the one before it, and the entry at the anchored count must have the anchored head hash.

## 5. Grow the log and anchor again

```sh
../fakehost.sh pre toolu_v4 "terraform destroy" >/dev/null
../fakehost.sh pre toolu_v5 "ls"
zaslon audit anchor --to-file anchors.jsonl --no-sign >/dev/null
wc -l < anchors.jsonl
zaslon audit verify --anchor anchors.jsonl
```

```text
       2
file: /path/to/zaslon-tutorial/home/Library/Application Support/zaslon/state/audit.jsonl
entries: 5
zaslon: no public key is pinned, so signatures were checked against the key each anchor names. Pin one with --pubkey or by putting audit-key.pub into the managed directory.
anchor: ok, 2 anchors checked, 0 signed, the newest covers 5 entries
status: ok
last_hash: 30f4d78581a82b2241f7bda7b341db2f784d19e4b12bc6485cf73b07bd5059a4
Store the last hash somewhere the agent cannot write. A chain that can be rewritten as a whole proves little without a hash kept elsewhere.
```

The second anchor covers five entries, and its `prev` is the hash of the first anchor.

## 6. Edit an entry

Copy the log and change the verdict of the denied call to `allow`, as someone covering a trace might:

```sh
cp "$(dirname "$(zaslon config path)")/state/audit.jsonl" copy.jsonl
sed "s/\"verdict\":\"deny\"/\"verdict\":\"allow\"/" copy.jsonl > edited.jsonl
zaslon audit verify --file edited.jsonl
```

```text
file: edited.jsonl
entries: 2
status: broken
first_break: line 3: hash does not match content
in file: edited.jsonl
```

The first break names the line. The two entries before it still verify, hence `entries: 2`. Exit code 1.

## 7. Cut the tail

Drop the last two entries. That removes the evidence of the last calls and leaves a chain that is consistent in itself:

```sh
head -n 3 copy.jsonl > cut.jsonl
zaslon audit verify --file cut.jsonl
zaslon audit verify --file cut.jsonl --anchor anchors.jsonl
```

```text
file: cut.jsonl
entries: 3
status: ok
last_hash: 77e4e47d276dc19fac3813c061a92b6fe560736a3c2890b6f8ec4773d5d14a40
Store the last hash somewhere the agent cannot write. A chain that can be rewritten as a whole proves little without a hash kept elsewhere.
file: cut.jsonl
entries: 3
zaslon: no public key is pinned, so signatures were checked against the key each anchor names. Pin one with --pubkey or by putting audit-key.pub into the managed directory.
anchor_problem: anchor 2 counted 5 entries, the log has fewer: the tail was cut off or the file was replaced
status: broken
```

The plain `verify` passes, because a shorter chain is still a chain. Only the anchor shows the cut. This is the case anchors are for: a cut tail, a rewritten file and a reordered or deleted entry pass a plain `verify` and fail the anchor check, see the [CLI reference](../reference/cli.md#verify).

## 8. Check the protection level

```sh
zaslon doctor | grep "Audit log resists"
```

```text
[ ok ] Audit log resists a rewrite: Protection level chain-only: the hash chain only proves consistency. Run zaslon audit anchor --to-managed as an administrator, or on a schedule, so a cut or a rewrite shows.
```

`doctor` reports the level as none, chain-only, anchored or signed. It stays `chain-only` here because the anchors are in the project directory, which the agent can write. The level rises only for anchors in the managed settings directory, which an administrator or a root job writes.

## Signing and where to store anchors

This tutorial did not run the following steps, because they change state outside the scratch directory:

- `zaslon audit keygen` creates the signing key and stores the private key in the macOS Keychain, the Linux Secret Service or a file with mode 0600. Without `--no-sign`, `zaslon audit anchor` signs with it.
- `--to-managed` appends the anchor to `audit-anchors.jsonl` in the managed settings directory, and `--to-command` pipes it to a command such as `logger -t zaslon-anchor`.
- `zaslon audit verify --pubkey FILE` checks the signatures against a public key you pinned.

Details are in the [CLI reference](../reference/cli.md#audit).

## Next

- Export the log for a SIEM: `zaslon audit export --format json|csv|otlp-json`.
