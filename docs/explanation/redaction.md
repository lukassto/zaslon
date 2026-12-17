# Redaction and decoding

The redactor replaces secret-shaped text in tool output with typed placeholders such as `[REDACTED:aws-access-token]`. It runs the same rules on tool input where a rule needs to read it.

A redaction can tell a person, see [notifications](../reference/cli.md#notifications).
## Which formats the rules know

The catalogue is the vendored gitleaks rule set plus hand-written rules in `internal/secrets/data/rules_extra.yml`: provider-published prefixes that the vendored set lacks or covers too loosely, and context rules where a credential name or a protocol field carries the value. Every rule has golden cases, positive and negative, in `internal/secrets`.

Two hand-written rules cover bare forms. A Telegram bot token is redacted without the word "telegram" nearby when it has the exact shape of a bot id (8 to 10 digits), a colon, `A` and 34 characters, as in a bot API URL. A Vault or OpenBao service, batch or recovery token (`hvs.`, `hvb.`, `hvr.`) is redacted from 20 characters on and needs a digit. Both also need an entropy floor, so a clock time, a file name such as `hvs.yaml` or a word after the prefix is left alone. A value next to a credential name such as `oauth2_refresh_token` is redacted by the name rules.

The same catalogue has a strict subset, the `literal_rules` of `limits.yml`: formats with a fixed provider prefix, plus the `bearer-token` and `basic-auth-credentials` rules for a value behind the Bearer or Basic scheme. The policy runs it over the command and the URL of a call before the call happens, see `secrets.literal-on-command-line` in the [policy reference](../reference/policy.md#what-is-denied-and-what-is-asked). Other rules that need a nearby name, generic high entropy rules and bare JWTs are not part of it.

## Example keys

The AWS rule has an allowlist inherited from the vendored set: a match that ends in `EXAMPLE` is left alone. That keeps the access key and secret key of the AWS documentation readable, and it applies the same way everywhere the catalogue runs: `zaslon redact` and the post hook for tool output. A key of the right shape that does not end in `EXAMPLE` is redacted in all of them. A real key that happens to end in `EXAMPLE` is not redacted either, which is a known limit of the allowlist.

## Decoding before the scan

A secret that was encoded is still a secret. Before the rules run, the redactor decodes spans of the text and runs the same rules over what they hold. The decoders are:

- base64 and base64url, padded or not
- hex
- percent encoding
- HTML entities
- `\uXXXX`, `\UXXXXXXXX` and `\xNN` escapes
- UTF-16 text, little or big endian, with or without a byte order mark
- shell quoting that splits a word (`AK''IA...`, `"AK"+"IA..."`, a backslash line break)
- reversed words that contain a digit
- invisible characters inside a word

A decoded span is reported only when a rule of at least the configured kind matches its text. An image, a hash or a token that decodes to nothing secret stays unredacted. When a rule matches, the encoded span in the original is replaced by the placeholder of that rule, so the output never holds the secret in either form.

The redaction is still idempotent: the placeholder replaces the whole span, so a second run finds nothing new.

## Bounds

All limits are counts, never durations, so one input always gives one answer. They are data in `internal/decode/data/decode.yml`:

- nesting depth 2, for example base64 of hex of text
- the first 4 MiB of a text is searched for spans
- 65536 decode attempts and 4 MiB of decoded text per call
- no span longer than 256 KiB is decoded
- decoded text must be mostly printable

The kind of rule that counts in decoded text is `decode.min_priority` in `internal/secrets/data/limits.yml`. The default keeps the generic entropy rule out, which stops decoded noise from being reported.

## What is not decoded

Nesting beyond depth 2, a reversed word that is itself encoded, substitution ciphers such as ROT13, text beyond the scan cap and spans that need more attempts than the budget are not decoded. The tests in `internal/secrets/decode_gaps_test.go` pin these gaps. They are listed in [what Zaslon does not stop](what-we-do-not-stop.md).

## Hidden characters

Output also goes through the hidden character check, see [untrusted content](untrusted-content.md#hidden-characters).
