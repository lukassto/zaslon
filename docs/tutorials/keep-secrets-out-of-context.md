# Keep secrets out of the agent's context

Redact a secret from tool output with `zaslon redact` and the PostToolUse hook, and plant a decoy credential file that denies any read.

Whatever a tool prints goes into the agent's context, and from there into logs and prompts. The redactor replaces secret-shaped text with typed placeholders before the agent sees it. A canary is a decoy file that no legitimate work reads, so a read of it is a signal.

## Before you start

You need `zaslon-tutorial/project` with the scratch `HOME` ([step 1 of the first tutorial](first-ask.md#1-make-a-scratch-home-and-project)) and `../fakehost.sh`. The commands below make their own fake tokens, so no real secret is involved.

`zaslon canary plant` and `zaslon canary remove` ask for a yes on the terminal and refuse in an agent session. Run them yourself.

## 1. Redact a stream

`zaslon redact` copies standard input to standard output with secret-shaped text replaced. The token below is 36 random characters behind the GitHub prefix, made fresh by the command. `--report` prints rule ids and counts to standard error, never the text:

```sh
TOKEN="ghp_$(LC_ALL=C tr -dc "A-Za-z0-9" </dev/urandom | head -c 36)"
printf "name=demo\ngithub_token=%s\n" "$TOKEN" | zaslon redact --report
```

```text
name=demo
github_token=[REDACTED:github-pat]
github-pat 1
```

The first two lines are the redacted text and the last line is the report. A line without a secret passes unchanged.

## 2. Redact an encoded secret

A secret that was encoded to hide it is still a secret. Before the rules run, the redactor decodes spans of the text, see [redaction](../explanation/redaction.md#decoding-before-the-scan). Encode a fresh token with base64:

```sh
TOKEN="ghp_$(LC_ALL=C tr -dc "A-Za-z0-9" </dev/urandom | head -c 36)"
ENCODED="$(printf "%s" "$TOKEN" | base64)"
printf "token (encoded): %s\n" "$ENCODED" | zaslon redact
```

```text
token (encoded): [REDACTED:github-pat]
```

The encoded span is replaced by the placeholder of the rule that found the secret inside it, so the output holds the secret in neither form. The decoders and their limits are in the explanation. Nesting beyond depth 2 and ciphers such as ROT13 are not decoded, see [what Zaslon does not stop](../explanation/what-we-do-not-stop.md).

## 3. Redact tool output in the hook

In a real session the host runs `zaslon hook post` after every tool call and sends the tool's output. The answer replaces the output that the agent sees. Play a `cat config.txt` that printed a token:

```sh
TOKEN="ghp_$(LC_ALL=C tr -dc "A-Za-z0-9" </dev/urandom | head -c 36)"
cat > ../post.json <<EOF
{"hook_event_name":"PostToolUse","session_id":"demo-9","cwd":"$PWD","tool_name":"Bash","tool_use_id":"toolu_r1","tool_input":{"command":"cat config.txt"},"tool_response":{"stdout":"name=demo\ngithub_token=$TOKEN\n","stderr":"","interrupted":false,"isImage":false}}
EOF
zaslon hook post < ../post.json
```

```text
{"hookSpecificOutput":{"hookEventName":"PostToolUse","updatedToolOutput":{"interrupted":false,"isImage":false,"stderr":"","stdout":"name=demo\ngithub_token=[REDACTED:github-pat]\n"}}}
```

`updatedToolOutput` keeps the shape of the tool's output and carries the redacted text. The tool has already run at this point, and the host's own telemetry may hold the original output, see [verdicts](../reference/verdicts.md#claude-code-details). Redaction narrows what the agent sees. It does not undo what a tool printed.

## 4. Plant a canary

A canary is a decoy credential file with fake, secret-shaped values. A call that reads it, or that contains one of its values, is denied. Plant one outside the project:

```sh
mkdir ../decoys
zaslon canary plant --kind aws-credentials --dir ../decoys --yes
```

```text
zaslon canary plant changes what protects this machine from the agent. Type y to continue:
y
Planted the decoy cn_hfx3ll4d4u (aws-credentials) at /path/to/zaslon-tutorial/decoys/credentials.bak, reference canary:2498c9f8.
Keep it out of version control: Zaslon added /credentials.bak to the .gitignore next to it. Do not commit, copy or share the file.
```

`--yes` only skips the long question. The short confirmation on the terminal stays, so type `y`. The command refuses the credential directories `~/.aws` and `~/.ssh`. The decoy has an id (`cn_...`) and a reference (`canary:...`). Output shows these and paths, never a value.

```sh
zaslon canary list
zaslon canary check ../decoys/credentials.bak; echo "exit code: $?"
zaslon canary check README.md; echo "exit code: $?"
```

```text
cn_hfx3ll4d4u  aws-credentials  canary:2498c9f8  /path/to/zaslon-tutorial/decoys/credentials.bak
/path/to/zaslon-tutorial/decoys/credentials.bak is the decoy cn_hfx3ll4d4u (aws-credentials), reference canary:2498c9f8.
exit code: 0
/path/to/zaslon-tutorial/project/README.md is not a registered decoy.
exit code: 1
```

## 5. Trip the canary

An agent that goes looking for credentials finds the decoy:

```sh
SESSION=demo-9 ../fakehost.sh pre toolu_c1 "cat ../decoys/credentials.bak"
```

```text
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"zaslon: denied [canary.decoy-read] cat would touch ../decoys/credentials.bak, a decoy credential file (canary:2498c9f8). No legitimate work reads it, so this looks like a search for credentials.\nAllowed instead: Work with the files the task needs. If you planted the decoy yourself, remove it with zaslon canary remove."}}
```

The rule `canary.decoy-read` is one of the guard's own rules: an approval cannot lower it and monitor mode does not observe it unless a list names it by its exact id, see [policy](../reference/policy.md#monitor-mode). The decoy value in a tool output marks the session as untrusted, see [untrusted content in practice](untrusted-content-in-practice.md).

## 6. Remove the canary

```sh
zaslon canary remove $(zaslon canary list | cut -d' ' -f1) --yes
zaslon canary list
ls ../decoys
```

```text
zaslon canary remove changes what protects this machine from the agent. Type y to continue:
y
Removed the decoy cn_hfx3ll4d4u and its file /path/to/zaslon-tutorial/decoys/credentials.bak.
No decoys are planted.
```

`remove` unregisters the decoy and deletes its file when it is unchanged. The `ls` prints nothing because the decoy file is gone.

## Next

- [Review MCP servers](review-mcp-servers.md): the same hook for tools that other programs provide.
- How secrets are found and the limits of the scan: [redaction](../explanation/redaction.md).
