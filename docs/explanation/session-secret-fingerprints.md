# Session secret fingerprints

A canary only catches a decoy. A real secret that the agent read can still leave the machine: a token the redactor replaced in a command output, a file read through `Read`, an environment dump. Zaslon remembers those values for the rest of the session and denies an outbound call that carries one.

## What is recorded

After a tool call, the values that the secret redactor reported are recorded. The tokens of a file that the credential path catalogue names are recorded as well, when the agent read that file with `Read`. A value counts only when it passes the thresholds in `internal/fingerprint/data/fingerprint.yml`: a minimum length and a minimum entropy per source. That keeps a short or repetitive value from matching ordinary words later. A token of a credential file that is made of words alone, each in one case and joined by `-`, `_`, `.` or `/` (a group name such as `developer-onboarding`), is skipped too: its entropy passes the threshold, and a fingerprint of it would deny every later command that names the group. The price is a gap: a random token of lowercase letters alone in a credential file is not recorded. A value the secret redactor reported is recorded whatever it looks like.

A credential file of `KEY=VALUE` lines (dotenv, `export KEY=VALUE`, INI) is read line by line, because such a file also holds values that are no secret and a fingerprint of one would deny every later command that mentions it. The key is never recorded. The value of a key that starts with a prefix that the build ships to every browser or app user (`NEXT_PUBLIC_`, `EXPO_PUBLIC_`, `VITE_`, `PUBLIC_`, `REACT_APP_`, `NUXT_PUBLIC_`, `GATSBY_`) is skipped. So are shell expansions (`$(command -v node)`, `${PODS_ROOT}`), the host of an `http`, `https`, `ws` or `wss` URL without user info, query or fragment, and a DNS name or a file path. The path segments of a URL or a path are still checked one by one, because a webhook URL keeps its secret there. The prefixes and schemes are data in the same file. A line that does not parse that way (a comment, a PEM block, JSON, a netrc line, a quote that is not closed) keeps the plain token rule, and so does every other value: tokens, passwords, connection strings with a user and password, URLs with a token in the query, JWTs. The secret redactor reports the values of a file that looks like an environment dump, public ones included, so the values skipped by these rules are dropped from its report when the call read a credential file.

The output of any other tool call gets the same treatment. The redactor reports every random looking value of an environment dump (`env`, `printenv`, a build log of `KEY=VALUE` lines) under the rule `env-dump-value`, a path such as `BAMBU=/tmp/bambu/build-cache` or a URL host as well as a token. Such a value is cut into the same public parts (shell expansion, host, path) and recorded as the rest: a value with no public part is recorded whole, as before, and a path or URL with a random segment (a webhook key) keeps that segment. A path segment is judged by the credential file rule, so a segment shorter than its minimum length is not recorded. The output is still redacted for the agent; only the fingerprint, and with it the denial of every later command that names the path, is gone. Nothing is recorded that the whole value would not have recorded.

Two gaps come with it (they hold for an environment dump too): a secret that has the shape of a DNS name (lower case labels, a dot, a last label of letters only) or of an absolute path is not recorded when no part of it is random enough alone, and a public prefix hides a secret that was put behind one by mistake. Such a value ships to every user anyway.

Only a fingerprint is stored, never the value: an HMAC-SHA256 under a random key of that session, a keyed rolling hash that finds candidates cheaply, and the length of the value. A value longer than 256 bytes is fingerprinted by its first 256 bytes. The set lives in a file next to the [taint state](untrusted-content.md) with mode 0600, holds at most 256 entries (the oldest are evicted first) and is removed with the session by the same cleanup.

The key sits in the same file, because every hook call is a separate process. Whoever can read the file can test guesses against it, so it has the protection of the state directory: owned by the user, not writable by others.

## What is checked

Before an outbound call, Zaslon searches the strings of the tool input and their decoded forms (base64, hex, percent encoding, entities, escapes, split quotes, see [redaction](redaction.md)) for the fingerprints. Outbound calls are shell commands (URLs, arguments, here-documents, commit messages), `WebFetch`, `WebSearch`, sub agent and notification tools, every MCP tool, and `Write` or `Edit` to a path outside the project. The tool list is data in the same file.

The search slides a window over the text for each distinct length in the set, at most 24 lengths, and confirms a candidate with the HMAC. Its cost grows linearly with the text. A text beyond 1 MiB is searched at its head and its tail, and the work for one call is capped at 4 MiB.

A hit is a deny with the rule id `secrets.session-secret-egress`, whatever the policy said. The message does not say which secret it was. The audit entry holds the fingerprint id, never the value, and the session is marked as untrusted. When the stored set is damaged, an allow becomes an ask with the rule id `secrets.session-fingerprint-unavailable`, because the call cannot be checked.

## What it does not stop

| Gap | Why |
|---|---|
| A value split over several calls | Each call carries a piece that is no secret on its own. |
| A value the agent transformed | Hashing, encryption, ROT13, reversal that is also encoded, or any change of the bytes breaks the match. Only the decoders listed above are undone. |
| A value the redactor never saw | A secret typed by the user, found in a file that is no credential path, or printed in a form no rule knows has no fingerprint. |
| A value read before the session started | Only what this session saw is recorded. |
| A value beyond the search caps | A text beyond the size caps is searched at its ends only, and spans beyond the decode caps are not decoded. |
| A leak through a channel that is not checked | A tool outside the list above, or a file written inside the project and then pushed. |

This is a net under the other rules, not a replacement for narrow credentials.
