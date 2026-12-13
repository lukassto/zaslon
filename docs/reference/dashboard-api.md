# Dashboard API

The dashboard pages talk to `zaslon-ui` through a JSON API under `/api/v1/`. The contract is data: [`ui/contract/api.v1.schema.json`](../../ui/contract/api.v1.schema.json) defines every request and response, and [`ui/contract/routes.json`](../../ui/contract/routes.json) lists the routes with the definition each one uses. The Go handlers, their tests and the fake API of the page tests read the same two files. A member is added without a new version. A removed or retyped member raises the version in the path.

## Conventions

- Every response is a JSON object. Times are UTC in RFC 3339. A page of results carries `next_cursor`, an opaque string that is empty on the last page.
- A failure is an `error` object with a stable `code` and a `message`, and the HTTP status that goes with the code: 400 `bad_request`, 401 `unauthorized`, 403 `forbidden`, `read_only`, `csrf` and `origin`, 404 `not_found`, 409 `conflict`, 413 `too_large`, 421 `host`, 429 `rate_limited`, 503 `unavailable`, 504 `timeout`, 500 `internal`. A refused proof of presence is 403 with `presence_required` or `presence_denied`, and a refusal of the guard commands behind a write is 403 with `refused`.
- A read never changes state. A write is a `POST`, `PUT` or `DELETE` with the header `X-Zaslon-CSRF`, a JSON body and the `Origin` of the page.
- A write needs two more things. The session must have changes enabled (`POST /api/v1/session/changes`), and the action must pass the same [proof of human presence](cli.md#proof-of-human-presence) as the command line, with the grace window of the dashboard session. Routes marked `presence` in `routes.json` ask for the proof, the others only need the armed session.
- The index is built from the audit log. While it is `building` or `stale`, reads answer from what is indexed and say so in the `index` member. The log is the source of truth, and `chain.ok` comes from verifying the log itself.

## Routes

| Method and path | Request | Response | Write |
|---|---|---|---|
| `GET /api/v1/session` |  | SessionInfo | no |
| `POST /api/v1/session/changes` | Arm | SessionInfo | no |
| `GET /api/v1/overview?days=N` |  | Overview | no |
| `GET /api/v1/needs-you` |  | NeedsYou | no |
| `POST /api/v1/needs-you/{id}/later` | Snooze | NeedsYou | no |
| `GET /api/v1/activity?verdict=&tool=&rule=&project=&session=&event=&q=&since=&until=&cursor=&limit=` |  | ActivityList | no |
| `GET /api/v1/activity/{id}` |  | EventDetail | no |
| `GET /api/v1/sessions?cursor=&limit=` |  | SessionList | no |
| `GET /api/v1/sessions/{id}` |  | SessionDetail | no |
| `GET /api/v1/approvals?all=` |  | ApprovalList | no |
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
| `PUT /api/v1/rules/policy` | PolicySave | PolicySaved | presence |
| `GET /api/v1/query/views` |  | QueryViews | no |
| `POST /api/v1/query` | QueryRequest | QueryResult | no |
| `GET /api/v1/health` |  | Health | no |
| `GET /api/v1/health/log?lines=&level=` |  | LogTail | no |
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

What each route does is in the `summary` member of its entry in `routes.json`.

## Live feed

`GET /api/v1/events` is a server-sent event stream. The server tails the audit log and sends an `audit` event for each new entry (data: `LiveEvent`), a `status` event when the index state changes (data: `LiveStatus`) and a `ping` every 20 seconds. The stream uses the session cookie and needs no header. It ends when the server shuts down.

## Query

`POST /api/v1/query` runs one `SELECT` over the views that `GET /api/v1/query/views` lists. The connection is read-only and holds no table of the index itself. The server refuses a second statement, a write and an attach, caps the rows (`limit`, at most `max_rows`) and stops the statement after `timeout_ms`. The views are `calls`, `decisions`, `rules`, `approvals`, `releases`, `sessions`, `probation` and `learn`.

## Compatibility

The API belongs to the dashboard and is not a public interface of the guard. It is served only on `127.0.0.1` and needs the session cookie, so a script cannot use it without a launch ticket from the terminal of the owner. See [the security of the dashboard](../explanation/dashboard-security.md).
