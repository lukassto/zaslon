# Architecture

How the Go packages are layered, who may import whom, and how a test enforces it.

## One call in the architecture

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../assets/architecture-dark.svg">
  <img src="../../assets/architecture-light.svg" alt="Architecture of one hook call: agent, hook, parser, policy and verdict in a row. Policy is made stricter by the session taint state, which is raised after web, MCP and issue text. Allow runs the tool, ask goes to the human who decides and sees why, yes runs the tool. Tool output passes the redactor, which masks secrets, and returns to the agent. The hook path has no network code." width="880">
</picture>

The hook path has no network code, see [the network, precisely](#the-network-precisely).

## The layers

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../assets/layers-dark.svg">
  <img src="../../assets/layers-light.svg" alt="Dependency graph of the Go packages from top to bottom. cmd, the composition root, depends on cli (commands and output), which depends on app (use cases, doctor, replay, rulestore, update). App depends on policy (verdict engine), domain (audit, messages) and host (hook, settings). Policy depends on leaf, domain on host and leaf, and host on leaf. Leaf (shell, secrets, fingerprint, taint, untrusted, config, trust, canary, osfs, blast, ctxfacts, banner, steps, version) depends on base (migrate, decode, semver, slashpath, fakesecret).">
</picture>

Dependencies point down only. A package imports a package of a lower layer, and only if its entry in `internal/archtest/data/layers.yml` lists it.

| Layer | What it may know |
|---|---|
| base | Nothing else of Zaslon. The file format migration shared by the loaders, the version parser and the path normaliser that reads Windows and POSIX paths in one slash form. |
| leaf | Base packages only. Parsing, secret catalogue, session secret fingerprints, taint state and its value provenance record, config, trust pins, canaries, the context probes of rules (git branch, uncommitted files, kube context, SSH session), and the outbox, routes and channel requests of the remote notifications. |
| host | Leaf packages. The adapter for Claude Code hooks and the settings installer. |
| domain | Leaf and host packages. The audit log and the message catalogue. |
| policy | Leaf packages. Turns a normalised call into allow, ask or deny. |
| app | Everything below. Maps hook input to policy calls, records the outcome, runs health checks, replays past transcripts, updates the binary, keeps the installed rules bundle. |
| cli | Everything below. One small struct per command, flags, exit codes. |
| cmd | Everything. The only place that reads the environment, the clock and the real file system. |

Nothing imports `cmd`.

The dashboard is a second program, `cmd/zaslon-ui`, and its packages are linked by that binary only, never by the hook. `internal/uiapi` (the API types) and `internal/uilog` (the diagnostic log) are leaf packages. `internal/uidata`, the audit index, is app layer code. `internal/uiapp`, the backend that answers the routes, and `internal/uiserver`, the HTTP server with its host, origin and session checks, sit in the cli layer, and `cmd/zaslon-ui` wires them together like `cmd/zaslon` does for the commands. The routes are in the [dashboard API](../reference/dashboard-api.md).

The analyst MCP server, `internal/mcpanalyst`, is app layer code that only `zaslon-ui` links, like the dashboard packages. It imports the API types and nothing else, and `zaslon-ui` hands it the dashboard backend.

## Dependency injection and the composition root

Packages do not reach for the outside world. The environment, the clock, the file system, HTTP and process execution arrive as small interfaces or functions. `cmd/zaslon` is the composition root: it fills those interfaces with the real implementations. Tests fill them with fakes, so no test needs a real home directory or a real network.

## Where data lives

Rules, defaults, wording and palettes are embedded YAML, not Go code: the secret catalogue in `internal/secrets`, defaults in `internal/config`, text in `internal/messages` and `internal/update`, and the layer matrix in `internal/archtest/data/layers.yml`. A change to behaviour that is only data is a change to a YAML file with a test, not to logic.

The message catalog is English. The dashboard words a few of its texts in German and Russian (`de.yml` and `ru.yml` next to `en.yml`, see [the dashboard API](../reference/dashboard-api.md#language)). That path is separate: `Catalog.Text`, which the hook, the CLI and the log use, never reads a translation, and a test proves it.

The built-in YAML (packs, shared lists, defaults, access data, the message catalog and the defaults of the remote notifications) is the authoring format. `make generate` compiles it into Go literals (`generated_*.go` in `internal/policy`, `internal/messages` and `internal/notify`), and the hook process runs on those, so it parses no YAML for built-in data. Only a user, project or managed policy file is parsed at run time. `make generate-check` fails when the generated files differ from the YAML, and a test proves that the generated tables and the YAML give the same rules and the same verdicts for the whole development corpus.

## How the rules are enforced

| Mechanism | What it checks |
|---|---|
| depguard (`.golangci.strict.yml`) | The same layer rules per package at lint time, `testing` outside test files, and `net` and `net/http` outside `internal/update`, `internal/notifysend` and the dashboard server `internal/uiserver`. |
| forbidigo | No `os.Getenv`, `time.Now`, `os.Exit`, `fmt.Print` or `log.Print` outside the composition root. |
| `internal/archtest` | The real import graph against `layers.yml`, including transitive dependencies. A new package under `internal/` without an entry fails the test. |
| Strict lint | Small functions, no globals, no init functions, wrapped errors, typed code. |

depguard sees direct imports in source files. `archtest` sees the whole dependency graph, so it also catches a network package pulled in by a third-party module.

## The network, precisely

The hook path never touches the network. Only four things do: the explicit `zaslon update` and `zaslon rules update` commands, the opt-in version check in `zaslon doctor`, `zaslon notify flush` and `zaslon notify test`, which send the queued [remote notifications](../reference/notify.md), and the dashboard server of `zaslon-ui`, which listens on `127.0.0.1` only and makes no outgoing connection. A person or the host's `Notification` hook starts the first three, and the guard hook never does: it only appends a small file to a local outbox.

The binary does link `net/http`, because the update command and the notification sender live in the same binary. What matters is what the hook can reach. The packages on the hook evaluation path (`hook`, `policy`, `shell`, `secrets`, `fingerprint`, `taint`, `audit`, `canary`, `untrusted`, `app`, `settings`, `doctor`, `config`, `messages`, `osfs`, `blast`, `ctxfacts`, `trust`, `rulestore`, `semver`, `slashpath`, `notify`) must not depend, directly or through any dependency, on `net`, `net/http` or `crypto/tls`. Two tests prove it:

- One checks that list of packages against the dependency graph and prints the import chain of any offender.
- One checks the claim from the other side: across the whole module, only `internal/update`, `internal/notifysend`, `cmd` and the dashboard packages `internal/uiserver`, `internal/uidata` and `internal/uiapp` reach the network, and `internal/cli` reaches it only through `internal/update`. `internal/notify` holds the outbox, the routes and every channel request as plain data and has no network import, so it is on the hook path list. `internal/notifysend` is the HTTP transport it is given, and only `cmd` imports it.

`internal/cli` is a single package that wires both the hook command and the update command, so the hook files cannot be checked alone. The stronger property, no network at all, is asserted for the packages the hook calls.

See [how it works](how-it-works.md) for the flow of a call and [`zaslon update`](../reference/cli.md#update) for how updates work.
