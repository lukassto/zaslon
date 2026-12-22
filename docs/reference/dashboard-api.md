# Dashboard API

The dashboard pages talk to `zaslon-ui` through a JSON API under `/api/v1/`. The contract is data: [`ui/contract/api.v1.schema.json`](../../ui/contract/api.v1.schema.json) defines every request and response, and [`ui/contract/routes.json`](../../ui/contract/routes.json) lists the routes with the definition each one uses. The Go handlers, their tests and the fake API of the page tests read the same two files. A member is added without a new version. A removed or retyped member raises the version in the path.

## Conventions

- The project of a call is the project directory in its audit entry: the root the host reports, or the working directory when it reports none. The index keeps it as a lexical clean-up of that path (`/work/app/` and `/work//app` are `/work/app`) and never resolves symlinks, because the index is rebuilt from the log on any machine. A call without a project has no value, so it is not in the `project` facet. `project` filters `GET /api/v1/activity`, `GET /api/v1/activity/export`, `GET /api/v1/sessions` and `GET /api/v1/search`, takes the cleaned path (several separated by commas) and is counted in the `project` facet of the Activity list. The full path is in the data, and the dashboard shows a home folder as `~`. The index format changed with this column, so an index file of an older version is deleted and built again from the log on the first start.
- Every response is a JSON object. Times are UTC in RFC 3339. A page of results carries `next_cursor`, an opaque string that is empty on the last page.
- `GET /api/v1/activity` returns the newest events first, `limit` of them (the configured default when absent, at most the configured maximum). Pass the `next_cursor` of a page as `cursor`, together with the same filters, to get the page after it. The cursor is a position in the log, so events that arrive meanwhile never shift or repeat a later page. `total` and the facet counts describe the whole selection, not the page, and stay the same on every page of one selection. The dashboard loads the Activity list this way while the reader scrolls and never holds the whole log.
- `GET /api/v1/sessions` pages the same way. Sessions come most recently active first, and the cursor is the position of the newest entry of the last session on the page, so a session that becomes active meanwhile jumps to the front without shifting or repeating a later page. `total` counts every session. `project` keeps the sessions that have a call in that project; each row still counts the whole session.
- `GET /api/v1/search` answers a question with one page of groups. The server reads the words of `q` (lower case, at least `search.min_term_bytes` long) and widens each with its synonyms from `search.synonyms` in the backend configuration (`internal/uiapp/data/uiapp.yaml`). A synonym is not widened again. `group=rule` (the default) lists the rules whose id, summary or pack holds a word. A typed word scores 2 and a synonym 1, the best score comes first, and rules with the same score keep the order of the rule list. Each rule group carries the rule, its call count and newest calls, and `matched`, the first `search.why_terms` words that matched, each with the typed word it stands for in `via` when it is a synonym. `group=session` lists the sessions that have a call matching any word, the one with the newest matching call first, each with the session summary, its matching call count and its newest matching calls. `cursor` and `limit` page through the groups. The cursor of a rule page is a position in the ranking, and the cursor of a session page is a position in the log like that of the activity list. `rules` counts every matching rule and `total_groups` every group of the kind, not the page. Words that match nothing, and a question with no word of enough length, give no groups. `project` narrows the calls of every group to that project: a session group stays only when it has a matching call there, and a rule group keeps its place in the ranking with the calls of the project, so its count can be 0. An unknown `group` or a cursor that is not a position is a 400.
- `GET /api/v1/search/synonyms` returns the synonym table, so that the command palette ranks with the same words as the search.
- `GET /api/v1/activity/export` writes every event that the filters select, not one page, so the file matches what `total` of the list promises. The filters are those of `GET /api/v1/activity`, without `cursor` and `limit`. `format` is `jsonl` (the default, one event per line), `csv` (a header row and one row per event) or `bundle` (a verified bundle, see below). The newest events come first. One export holds at most `export.max_rows` rows (100000 by default, in the index configuration), so the cap cuts off the oldest ones. The headers `X-Zaslon-Export-Total` (rows that match), `X-Zaslon-Export-Rows` (rows written) and `X-Zaslon-Export-Truncated` (`true` when the cap cut something off) come before the first row, and the dashboard says so when it happens. The rows are streamed, so a large export does not sit in memory. An unknown `format` or a malformed time is a 400 before anything is written. The export is a read: it passes the same host, origin and session checks as every other route. It holds what the index holds, the shapes and previews that the audit log already redacted, and never the raw command text. A CSV cell that starts with `=`, `+`, `-`, `@`, a tab or a carriage return gets a leading apostrophe, so a spreadsheet shows it as text and does not run it as a formula.

`format=bundle` returns one JSON file, `zaslon-audit-bundle.json`, with the selected entries exactly as the audit log stores them, the commitments to the entries up to the covering anchor, and that anchor: the format of [`zaslon audit export --out`](cli.md#verified-bundles-export-and-verify-export), which `zaslon audit verify-export` checks offline. It uses the same filters, the same checks and the same row cap and `X-Zaslon-Export-*` headers as the other formats, and the newest rows are kept when the cap cuts. Unlike them it reads the audit log again, not the index, and the whole bundle is built before the first byte is written. It needs an anchor in the managed directory that counts the newest selected entry. When there is none, or the log and the anchor disagree, the route answers with `conflict` (409) and the `details.reason` that the page words in its own language: `no_store` (the platform has no managed directory), `anchors_unreadable`, `no_anchor`, `not_anchored_yet` (an anchor exists, but the newest selected entry is newer), `no_entries`, `log_broken`, `anchor_mismatch` or `index_behind` (the index has entries the log no longer holds), and `too_large` (413) when the excerpt needs more records than one bundle may hold. The bundle holds nothing that the audit log does not, so no secret can be in it. What a verified bundle proves and what not is in [share a verified audit excerpt](../how-to/share-a-verified-audit-excerpt.md).
- A failure is an `error` object with a stable `code` and a `message`, and the HTTP status that goes with the code: 400 `bad_request`, 401 `unauthorized`, 403 `forbidden`, `read_only`, `csrf` and `origin`, 404 `not_found`, 409 `conflict`, 413 `too_large`, 421 `host`, 429 `rate_limited`, 503 `unavailable`, 504 `timeout`, 500 `internal`. A refused proof of presence is 403 with `presence_required` or `presence_denied`, and a refusal of the guard commands behind a write is 403 with `refused`.
- Every request under `/api/v1/` carries the session key in the header `X-Zaslon-CSRF`, reads included. A missing or wrong key is a 403 with the code `csrf`. The live feed `GET /api/v1/events` takes it as the query parameter `csrf` instead, because an `EventSource` cannot set a header. See [the security of the dashboard](../explanation/dashboard-security.md).
- A read never changes state. A write is a `POST`, `PUT` or `DELETE` with the same header, a JSON body and the `Origin` of the page.
- A write needs two more things. The session must have changes enabled (`POST /api/v1/session/changes`), and the action must pass the same [proof of human presence](cli.md#proof-of-human-presence) as the command line, with the grace window of the dashboard session. Routes marked `presence` in `routes.json` ask for the proof, the others only need the armed session.
- Every save of the policy file keeps the old text under `policy-history/` of the configuration folder, and the newest `policy_history_max` versions (50 by default, in the backend configuration) stay. `POST /api/v1/rules/policy/restore` validates the kept version like a draft before it asks for the proof, and answers 400 when it no longer validates under the current rules.
- The index is built from the audit log. While it is `building` or `stale`, reads answer from what is indexed and say so in the `index` member. The log is the source of truth, and `chain.ok` comes from verifying the log itself.

## Routes

| Method and path | Request | Response | Write |
|---|---|---|---|
| `GET /api/v1/session` |  | SessionInfo | no |
| `POST /api/v1/session/changes` | Arm | SessionInfo | no |
| `GET /api/v1/overview` |  | Overview | no |
| `GET /api/v1/needs-you` |  | NeedsYou | no |
| `POST /api/v1/needs-you/{id}/later` | Snooze | NeedsYou | yes |
| `GET /api/v1/activity` |  | ActivityList | no |
| `GET /api/v1/activity/{id}` |  | EventDetail | no |
| `GET /api/v1/sessions` |  | SessionList | no |
| `GET /api/v1/sessions/{id}` |  | SessionDetail | no |
| `GET /api/v1/approvals` |  | ApprovalList | no |
| `POST /api/v1/releases` | CreateRelease | ApprovalResult | presence |
| `DELETE /api/v1/approvals/{id}` |  | Revoked | armed |
| `GET /api/v1/learn` |  | LearnState | no |
| `GET /api/v1/learn/{id}/evidence` |  | LearnEvidence | no |
| `POST /api/v1/learn/{id}/apply` |  | ApprovalResult | presence |
| `POST /api/v1/learn/{id}/dismiss` | DismissRequest | LearnState | armed |
| `POST /api/v1/learn/{id}/undismiss` |  | LearnState | armed |
| `GET /api/v1/rules` |  | RuleList | no |
| `GET /api/v1/rules/policy` |  | PolicyFile | no |
| `POST /api/v1/rules/validate` | RuleDraft | RuleValidation | no |
| `POST /api/v1/rules/try` | RuleTryRequest | RuleTry | no |
| `POST /api/v1/rules/replay-diff` | ReplayDiffRequest | ReplayDiff | no |
| `POST /api/v1/rules/from-event` | RuleFromEventRequest | RuleFromEvent | no |
| `PUT /api/v1/rules/policy` | PolicySave | PolicySaved | presence |
| `GET /api/v1/query/views` |  | QueryViews | no |
| `POST /api/v1/query` | QueryRequest | QueryResult | no |
| `GET /api/v1/health` |  | Health | no |
| `GET /api/v1/health/log` |  | LogTail | no |
| `GET /api/v1/settings` |  | Settings | no |
| `PUT /api/v1/settings` | SettingsSave | Settings | presence |
| `GET /api/v1/events` |  | LiveEvent | no |
| `POST /api/v1/settings/logo` |  | LogoResult | presence |
| `GET /api/v1/theme/presets` |  | ThemePresets | no |
| `POST /api/v1/approvals` | CreateApproval | ApprovalResult | presence |
| `POST /api/v1/releases/preview` | CreateRelease | ReleasePreview | no |
| `GET /api/v1/rules/policy/versions` |  | PolicyVersions | no |
| `POST /api/v1/rules/policy/restore` | PolicyRestore | PolicySaved | presence |
| `GET /api/v1/rules/{id}` |  | RuleDetail | no |
| `GET /api/v1/learn/{id}/replay` |  | LearnReplay | no |
| `POST /api/v1/rules/draft` | RuleDraft | DraftReply | no |
| `GET /api/v1/activity/export` |  | application/x-ndjson, text/csv for `format=csv`, or application/json for `format=bundle` | no |
| `GET /api/v1/search` |  | SearchResults | no |
| `GET /api/v1/search/synonyms` |  | SearchSynonyms | no |
| `POST /api/v1/session/grace/end` |  | SessionInfo | no |
| `GET /api/v1/trusted-hosts` |  | TrustedHostList | no |
| `POST /api/v1/trusted-hosts/check` | TrustedHostCheck | TrustedHostCheckResult | no |
| `POST /api/v1/trusted-hosts` | TrustedHostAdd | TrustedHostResult | presence |
| `POST /api/v1/trusted-hosts/remove` | TrustedHostRef | TrustedHostRemoved | presence |
| `PUT /api/v1/trusted-hosts/note` | TrustedHostNote | TrustedHostResult | armed |
| `GET /api/v1/grants` |  | GrantList | no |
| `POST /api/v1/grants/check` | GrantCheck | GrantCheckResult | no |
| `POST /api/v1/grants` | GrantAdd | GrantResult | presence |
| `POST /api/v1/grants/extend` | GrantExtend | GrantResult | presence |
| `POST /api/v1/grants/revoke` | GrantRef | GrantRevoked | armed |
| `GET /api/v1/taint` |  | TaintList | no |
| `POST /api/v1/sessions/{id}/release` | ReleaseSession | ReleaseSessionResult | presence |
| `GET /api/v1/notify` |  | Notify | no |
| `PUT /api/v1/notify` | NotifySave | Notify | presence |
| `POST /api/v1/notify/test` | NotifyTestRequest | NotifyTestResult | presence |

What each route does is in the `summary` member of its entry in `routes.json`.

## Live feed

`GET /api/v1/events` is a server-sent event stream. The server tails the audit log and sends an `audit` event for each new entry (data: `LiveEvent`), a `status` event when the index state changes (data: `LiveStatus`) and a `ping` every 20 seconds. The stream uses the session cookie and needs no header. It ends when the server shuts down.

## Query

`POST /api/v1/query` runs one `SELECT` over the views that `GET /api/v1/query/views` lists. The connection is read-only, so a statement cannot change the index. The server refuses a second statement, a write and an attach, caps the rows (`limit`, at most `max_rows`) and stops the statement after `timeout_ms`. The views are `calls`, `decisions`, `rules`, `approvals`, `releases`, `sessions`, `projects`, `probation` and `learn`. `calls`, `approvals`, `releases`, `learn` and `probation` have a `project` column. `sessions` has `projects`, the projects of the session separated by commas, and `projects` has one row per project with `calls`, `allow`, `ask`, `deny`, `sessions`, `first_seen` and `last_seen`.

## Compatibility

The API belongs to the dashboard and is not a public interface of the guard. It is served only on `127.0.0.1` and needs the session cookie, so a script cannot use it without a launch ticket from the terminal of the owner. See [the security of the dashboard](../explanation/dashboard-security.md).

## About

`GET /api/v1/settings` carries `about` for the About tab: the version of the guard (the same value as `version` of `GET /api/v1/health`), the state directory, the audit log file, the config directory and the user policy file. Every other fact of the tab is fixed text of the page.

## Language

`GET /api/v1/settings` carries `language`, and `PUT /api/v1/settings` takes it: `system`, `en`, `de` or `ru`. The server stores it in `ui.yml` and refuses any other value with `bad_request`. A missing or unknown value in the file reads as `system`. The value chooses the language of the page and of the sentences that the server words itself: the Needs-you cards (titles, labels, buttons, relative times), the health details and fixes, the learn reasons, the reason and pack texts of an event and the intent and reason of every built-in rule (`summary` in the rule list and search, `summary` and `reason` in the rule detail). Codes, ids, verdicts, enum values, rule ids, paths and every other value are never translated. The page picks its own language, for `system` the first language of the browser that the dashboard speaks, else English. The front end keeps its texts in `ui/i18n/<language>.json`; a text missing in a language is shown in English.

### Language of a request

Every route accepts the query parameter `lang` (`en`, `de` or `ru`) and reads the `Accept-Language` header. The server picks the language in this order:

1. The `lang` parameter, which is the language the page shows.
2. The saved `language` of `ui.yml`, unless it is `system`.
3. The first language of `Accept-Language`, in the order of its `q` values, that the server has.
4. English.

A value the server has no catalog for counts as not given, so a new language in the page never breaks a response. A text that a language has not translated is English, key by key. The rule texts are keyed by rule id (`rule.<id>.intent` and `rule.<id>.reason`) in `de.yml` and `ru.yml` only, English is the text of the policy pack, and a test fails when a built-in rule lacks an entry or an entry has no rule. The `yaml` of a rule detail, the examples and the rules of the user's policy file are never translated. The translations are `internal/messages/de.yml` and `ru.yml`, a plural is written `{n, plural, one {# file} other {# files}}` and Russian gives all four forms `one`, `few`, `many` and `other`.

Three kinds of text stay English in every language, on purpose:

- The `message` of an `error` object. The page shows its own text for the stable `code`.
- Text that a guard command prints and that no catalog template produced, such as a YAML parser error in a rule draft.
- The sentences that the hook gives the agent, the output of every command and the log. They are the interface of the agent and of the documentation. The hook and the commands never read the language of a request.

The learn sentences come from `zaslon learn`, which the dashboard runs in English. The server finds the catalog template that produced a sentence and words it again, and a sentence it cannot place stays English.

The health checks work differently, because their sentences are built from parts. The dashboard runs `zaslon doctor --json --message-ids`, which prints each text of a check as its id in `internal/doctor/texts.yml` or the message catalogue with its parameters (paths, commands, counts), and the server fills the template of the language: the key is `health.<id>` in `de.yml` and `ru.yml`, and English stays the text of the doctor. A test fails when a doctor text lacks an entry in either language, when an entry has no text, or when a placeholder differs. The checks of Zaslon itself (`zaslon.*`) are marked the same way, with their keys in the message catalogue (`doctor.zaslon.*`, `de.yml` and `ru.yml` carry the translations) and every item of a joined sentence (policy files, MCP trust, file facts) on its own. Only an error text of Go that a check quotes stays English. The terminal output of `zaslon doctor` and the hook never read a language. A check carries its fix twice: `fix` is the command alone (for example `zaslon init`), taken from the backticks of the worded sentence so that a copy never holds a translated word, and empty when the fix has no `zaslon` command; `fix_note` is the sentence in the language of the request.

## Rule drafts

The server holds no model. `POST /api/v1/rules/draft` answers `available: false` with a message that drafts come from the analyst agent through the MCP `draft_rule` tool. A draft the agent writes is judged like any text: `validate`, `try` and `replay-diff` run the real guard on it under a temporary home, and `PUT /api/v1/rules/policy` saves it after the proof of presence, with the old file kept as a version.

## Rules from a recorded call

`POST /api/v1/rules/from-event` drafts one rule for a recorded call, so that the Rules page can open with it. The request names the event and may name a verdict (`allow`, `ask`, `deny`), a scope (`project` or `user`) and a width (`shape`, `verb` or `program`). Without them the server proposes a verdict (an ask becomes an allow, an allow an ask), the project of the call and the narrowest width. The answer lists what can be picked for this call (`verdicts`, `scopes`, `widths`) and holds the YAML `block` of the rule with its `rule_id`, `match` (what it names, in a few words), `intent` and `reason` in the language of the request. The route writes nothing: the page puts the block into its editor, where `validate`, `try` and `replay-diff` judge it and `PUT /api/v1/rules/policy` saves it after the proof of presence.

The block is built from the shape that the audit keeps, never from the raw tool input, so it holds no secret and no operand. A shell call becomes an `argv` rule with the program, its leading words and its literal flags, in three widths that differ from each other. An allow is the exact argument vector, so it needs a shape without variable parts. A call of a file or fetch tool (`Write`, `Edit`, `MultiEdit`, `Read`, `WebFetch`) becomes a rule that matches the tool by name. A project scope writes `applies_in` with the project directory and the `in_cwd` examples that the policy format asks for. The id starts with `user.` and never equals an id that the policy file already holds.

When no rule can be drafted, `block` is empty and `refusal` says why, in words. The reasons are a call that has no shape in the audit, an MCP tool or an unlisted tool, a project directory that holds pattern characters, and an allow that must not exist: for a call that reaches the guard or its files, for a rule that no allow can lower, for a deny, for a tool call and for a shape with variable parts. The list of `verdicts` leaves out an allow that is refused for the call itself.

## Notifications

The Notifications tab of Settings edits `notify.yml`, the file of [remote notifications](notify.md). `GET /api/v1/notify` returns the channels, each with its `digest` (`enabled`, `weekday`, `hour`, see [weekly digest](notify.md#weekly-digest)), the routes of the four event kinds that have a route, the list of `weekdays`, the quiet hours, the rate limit, the dedupe window and the timeout, the allowed ranges, and per channel whether it is paused and how its last send ended. Nothing is on until a channel is enabled, and a missing file reads as no channels.

- A credential (`url`, `token`) is a reference: `kind` is `none`, `keychain` or `file`, and `ref` is the keychain entry name or the path. The server never reads a credential file or the keychain for this route, accepts no secret value, and stores none. The keychain entry is made with the tool of the platform, see [credentials](notify.md#credentials).
- `PUT /api/v1/notify` replaces the whole file after the proof of presence. The server writes the document in the order of the examples, then checks it with the parser of `zaslon notify`, so a saved file is one that the guard accepts. A refused document answers `bad_request` with the key paths at fault and no value. `base_hash` is the `hash` of the read: a file that changed since answers `conflict`, and a file that has a problem answers `refused` and is not overwritten. Comments in the file are not kept.
- `POST /api/v1/notify/test` runs `zaslon notify test CHANNEL --format json` (with `--digest` when `digest` is true, which sends the weekly digest of this moment) and answers `ok` and, on a failure, the failure kind in `message` (`transient`, `rate_limited`, `forbidden`, `not_found`, `bad_request`, `ambiguous` or `credential`). The dashboard process opens no connection of its own. The channel must be saved and enabled, otherwise the answer is `refused` or `not_found`. The test message holds no event data, and a digest holds counts and rule ids only.
- The events and the message text are the ones of `zaslon notify`: the settings never add a command, a path or a secret to a message.

## Logo upload

`POST /api/v1/settings/logo` takes the raw bytes as the body, with the content type `image/svg+xml` or `image/png`, at most 256 KiB. An SVG is rebuilt from an allowlist of elements and attributes and refused when it holds a script, a link, an image, a style or an event handler. The logo is returned as a `data:` URL and is only ever shown as an image.

## What the server derives for the pages

- A card of `GET /api/v1/needs-you` carries its evidence rows, the command shape or scope it is about (`sample`), the rule behind it, what its Approve and Dismiss buttons do (`approve`, `dismiss`) and, when approving lowers protection, what it loosens (`loosens`). The kinds are learn suggestions, tool classifications (a learn suggestion with a `classify` class), approvals that the probation suspended, releases that end soon, tainted sessions and the doctor's notices. Only a learn suggestion and a classification can be approved in the card, the others offer Open, Dismiss and Later. `POST /api/v1/needs-you/{id}/later` hides an item for `hours` (the default is `needs.default_snooze_hours`, at most `needs.max_snooze_hours` in the backend configuration, otherwise a 400). It is a write of the dashboard's own state file, so it needs an armed session, but no proof of presence. The `id` must be an item that waits now, otherwise the answer is 404. Each call drops the entries of the file that no longer hide an item, so the file stays as small as the list. The wording comes from the message catalogue.
- `GET /api/v1/approvals?all=1` adds `lowered` (the calls an approval lowered) and `by` (`ui` or `cli`) to every item, and a `history` of the approvals that ended. The history is built from the audit log, because a revoked approval leaves the approvals file: an entry with an expiry that has passed is `expired`, one with an expiry ahead is `revoked`, and one whose end the log does not say is `ended`.
- `GET /api/v1/rules` lists the rules of the user policy file next to the built-in ones, with their `layer` (`embedded` or `user`), the calls each decided in the last 30 days (`hits`) and whether it is `locked`. `GET /api/v1/rules/{id}` adds the rule as it is written (`yaml`), its `reason`, its `tags` and its golden `examples`.
- A session row has `taint_at`, the time of its first tainted call.
- `GET /api/v1/health` takes `latency` from the diagnostic log. The hook writes no timing there, so without samples the server runs `zaslon doctor --timing` a few times and keeps the figures for a few minutes. The figure is the time from start-up to the first verdict, not the whole life of a hook process.

## What the audit log does not hold

The sealed audit entry has no field for who decided, for the agent or for the type of a subagent, and it gets none. The dashboard derives what is safe to derive and leaves the rest empty:

- `decided_by` is `ui` or `cli` when the entry says so (`confirmed_by`), `monitor` for an entry that monitor mode only observed, `release` or `approval` when an approval lowered the ask, `learned` when the entry that created that approval has the reason `learned`, `tool_class` for a call of a tool that a person classified (the entry that created the classification has the reason `tool-class`), `human_yes` for an ask that a later `post` entry with the same tool use shows as run, `human_no` for an ask without one, and `rule` otherwise. The overview counts the same values in `breakdowns.decided_by`.
- `outcome` is `stopped` for a deny and for an ask that never ran, and `ran` for an allow and for an ask that ran. It is empty for entries that are not calls.
- The `agent` facet counts the host program that made the call (the filter is `agent`). The `subagent` facet, the `taint_source` of a session and its `subagent_types` are empty lists or empty strings until the log records them.
- The `confirmed_by` facet (and filter) counts `ui`, `cli` and `none` for entries that no one confirmed, and the `session` facet counts calls per session.
- `series` of `GET /api/v1/activity` holds the verdicts per hour of the filtered selection, oldest first, so the chart follows the search, the facets and the range.

A filter with several values writes them separated by commas, for example `verdict=ask,deny`. Every value of one facet is an alternative, different facets must all match.

## Session key

The server makes a session key when it trades the launch ticket for the session cookie. It sends the key only in the `Location` of that redirect, as the fragment `/#zk=<key>`, so it never reaches a server, a log or the cookie jar. The page keeps it in `sessionStorage` and removes the fragment from the address. The index page and the static files hold no secret and need only the cookie. The key is both the proof that the caller is the page and the anti-forgery token of a change.

## Grants

The Grants tab of Approvals runs on the same service as [`zaslon grant`](cli.md#grant), so the checks, limits and audit entries are the same, and the page can never be looser than the command line.

- `GET /api/v1/grants` lists the grants in force (the soonest end first, forever grants last) in `items`, the ended grants that the file still holds in `expired` (newest first, kept for `retain.expired_for` and at most `retain.expired_max`, see `internal/grant/data/grant.yaml`), the bounds of a lifetime in `limits`, and the folders of earlier grants in `suggest_scopes`. Each item has the whole `id`, the folder (`scope` with `~`, `scope_dir` absolute), the `globs`, `lowers` (`config` for the config files of tools, `instructions` for the instruction files of a project, only when a glob can match one) with the rule ids in `rules`, `created`, `expires` (empty for a forever grant), `last_used` and `uses`. The last two come from the audit entries `grant` with the reason `used:ID`. `problem` is `corrupt` or `unreadable` when the grants file cannot be trusted: the hook counts every grant as absent then.
- `POST /api/v1/grants/check` judges a folder, the globs and the lifetime and writes nothing. It gives a refusal code for the folder (`empty`, `relative`, `escape`, `missing`, `root`, `home`, `protected`), one for each glob (`empty`, `too_long`, `relative`, `escape`, `syntax`, `duplicate`), `globs_issue` (`none` or `count`) and `lifetime_reason` (`too_short`, `too_long`). `ok` is false while any of them is set. `broad` lists the globs that have no literal file-name part (`*`, `**`, `*.md`): a warning, never a refusal. `scope.wide` is set when several git projects lie directly below the folder. The page turns the codes into sentences.
- `POST /api/v1/grants` prepares the request again with the same checks, so a refused folder or glob is a 403 or 400 with `details.reason` and nothing is written. A forever grant needs `confirm_forever: true` and `confirm` equal to the folder typed out again; the server asks the two questions of `zaslon grant add --forever` with those answers and refuses the grant when either is missing, so a client cannot skip them. It then proves presence, writes the grant and the audit entry `created:ID` with `confirmed_by: ui`.
- `POST /api/v1/grants/extend` moves the end of a timed grant by `add_seconds`, counted from its current end and capped at the longest lifetime counted from now. The id stays the same. A forever grant, an ended grant or a grant that already ends at the cap is a 409 with `details.reason` `forever`, `expired` or `at_limit`. It proves presence and writes `extended:ID`.
- `POST /api/v1/grants/revoke` ends a grant and writes `revoked:ID`. Revoking tightens the guard, so as for an approval it needs the armed session and no proof of presence. There is no undo route: the page keeps the revoke back for the length of the undo toast and sends it afterwards, and Undo within that time only cancels the pending request. A grant is never created again without the checks above.
- `id` in `extend` and `revoke` may be a unique prefix of at least `min_prefix` (7) characters, as in the command line. An ambiguous prefix is a 400.

## Trusted hosts and releasing a session

- `GET /api/v1/trusted-hosts` lists the entries of `taint.trusted_hosts` in the user config file, newest first, each with its `type` (`ip`, `cidr`, `host` or `wildcard`), the size and bounds of an IPv4 range, the `note`, `added_at` and `last_used`. `added_at` is empty for an entry that was written outside the dashboard, and `last_used` is empty until a fetch has passed because of the pattern. The `problem` field is `invalid` when the list in the file does not parse, because the hook then trusts no host at all.
- `POST /api/v1/trusted-hosts/check` judges a pattern with the parser of the hook (`taint.NewHostSet`) and writes nothing. `issue` is empty, `duplicate`, `covered` (an entry already trusts everything the pattern would, named in `detail`) or `refused`, with a code and a number in `detail` (`network_wide:8`). The page turns the codes into sentences.
- `POST /api/v1/trusted-hosts` judges the pattern again, needs `confirm` to equal the canonical pattern (host bits of a CIDR range cleared, lower case), proves presence and edits the config file with the same comment-keeping edit as `zaslon config set`. A refused pattern, a duplicate or a note longer than `trusted.note_max` is a 400 or a 409 and changes nothing. `POST /api/v1/trusted-hosts/remove` proves presence and removes one entry. Both write an audit entry with `confirmed_by: ui`.
- `PUT /api/v1/trusted-hosts/note` saves the note of one entry. It changes only the notes file `trusted-hosts.json` in the config directory, which holds each note and the time the entry was added, so it needs an armed session and no proof of presence.
- `last_used` comes from `trusted-hosts-used.json` in the state directory. The hook records the pattern that let a WebFetch or a shell network command pass without taint, at most once per `trusted_use_gap` for the whole file, without a lock, and ignores every error. A failed record never changes a verdict.
- `GET /api/v1/taint` lists the sessions whose taint state still exists, with the kinds and references of the sources (a host or a command name, never an argument). A session without a state file has nothing to release and is not listed. The Needs you tab shows the ones that made a call in the last ten minutes.
- `POST /api/v1/sessions/{id}/release` does what `zaslon taint clear --session` does, through the same function (`taint.Store.Release`). `id` is the session id of the audit, at least 16 hex characters. The body needs `confirm` set to the word `release`, and the call proves presence. An unknown session is a 404 and a prefix that matches more than one is a 409. A release has no undo.
