# Use the dashboard

The dashboard is a local web page for reading the audit log, the rules and the approvals of Zaslon. It runs on your machine, listens only on `127.0.0.1` and starts read-only. This page shows how to start it, how to allow changes, how to set the language and how to export the log. Why the server is safe to run is in [the security of the dashboard](../explanation/dashboard-security.md).

## Start it

The dashboard is a second program, `zaslon-ui`, that lives next to `zaslon`. Install both with the installer:

```sh
sh install.sh --with-ui
```

An existing install gets it with `zaslon ui install`. Then run it from a terminal:

```sh
zaslon ui
```

Your browser opens on the dashboard. If it does not, the terminal prints a link that works once, for one minute. Over SSH, or on Linux without a display, only the link is printed. `zaslon ui --no-open` never opens a browser, and `--port N` picks the port you want to bookmark. Stop it with Ctrl-C. It also stops after 30 idle minutes.

`zaslon ui` refuses inside an agent session, on purpose. Run it in a terminal of your own. A second `zaslon ui` finds the running dashboard and prints a fresh link for it. The flags are in the [CLI reference](../reference/cli.md#ui).

## Read the log

The sidebar groups the pages under Work (Overview, Approvals, Activity, Sessions), Policy (Rules, Learn) and Explore (Query), with Health and Settings at the bottom.

### Overview

Overview answers one question: does anything need you. The Needs you queue shows one card at a time with its single main button, and the arrows next to the count, or the keys `←` and `→`, page through the rest without deciding anything. `a` approves and `d` dismisses the open card. When nothing waits it says so. Below the queue, four numbers cover the last 24 hours: Decisions, Asks, Denies and the median hook time. A stacked chart shows the allowed, asked and denied calls for each hour, and hovering a bar reads out its hour. Recent decisions lists the five latest calls live. Scrolling down while it updates keeps your place and shows an "N new" button, and a row opens the explanation of that decision. The breakdown by who decided, the top stops and the health notice live on Activity, Rules and Health.

### Approvals

Approvals has five tabs, and the tab is in the address (`#/approvals?tab=trusted`). The button at the top right belongs to the tab: Review next on Needs you, New release on Releases, Add trusted host on Trusted hosts, and none on Typed approvals and History. Needs you lists the untrusted sessions that are still running, each with the reason and the buttons Release session and Open session, which opens the session. Releases and Typed approvals list the approvals in force, History the ones that ended. A Revoke button appears when you point at a row. Trusted hosts manages `taint.trusted_hosts`. A row shows the pattern, its type, scope, note, when it was added and when it was last used. The type and scope columns drop out on narrow windows. Add trusted host asks for a pattern with a live check, then for the host typed again, and a row has a menu to copy the pattern, edit its note and remove it with an undo. [Your own servers](../explanation/untrusted-content.md#your-own-servers) says what a trusted host changes. Release session is the dashboard form of `zaslon taint clear --session`: a session that is tainted also shows a status card with the same button, and the scoped release for one hour is off for it. The dialog asks you to type `release` and has no undo.

### Activity

Activity has no primary button. Its header holds the title and a menu with the export. Under it a filter row holds the search, the period (24 hours, 7 days, 14 days) and the chips Verdict, Decided by, Project and Rule; each chip opens a list with counts, and More filters shows the remaining groups. Clear filters resets all of them. The chart shows the calls per hour, with the legend for allow, ask and deny in its header. A folded summary holds who decided and the rules that stopped the most calls. The table below shows a verdict marker per row, a tag on calls of a tainted session, and a day heading that stays on top while you scroll. It loads older decisions while you scroll and says when the period ends. Live decisions that match the filters appear on top. While you read further down, a pill "N new decisions" counts them instead and never moves the page. A click on a row opens the explanation, with Create rule as its main action.

### Sessions

Sessions shows the lanes of the running and recent sessions above a list with the agent, the directory and the state of each one. A click opens the session page (`#/sessions?session=...`): its lane, the facts, the taint status with its reason, and the calls since the taint. Release session is the main action of a tainted session only.

Learn has three tabs: Suggestions, Held back and History (`#/learn?tab=held`). Suggestions shows one card at a time with a pager. The card shows what Zaslon saw (how often and on how many days you allowed the shape, the rule, the project, the last time) and, under it, the exact approval that Approve would create, as a diff with the added lines marked `+`. Below the diff are the probation text, the reason for the suggestion with the asks per day, and the recorded runs in a collapsed section called Evidence. Approve is the one primary button. It asks for the confirmation, the card leaves at once, and the approval is sent after ten seconds unless you undo it from the toast. Dismiss, with the same ten seconds to undo, stops the shape from being suggested again. Later moves the card to the end and writes nothing. The keys `a` and `d` approve and dismiss the open card. Held back lists the patterns that have not reached the thresholds yet, with the reason, and History lists the learned approvals that were made and the shapes that were dismissed.

Rules has three views under one title: Rules, Try and Policy file (`#/rules?tab=try`). Rules is the browser: filter the list by words, pack, verdict and origin, pick a rule to read what it does, when it applies and how often it decided, and open its own page with Open rule page (`#/rules?open=git.push-force`). That page has a link back to Rules in its header and no action of its own. New rule, the primary button of the browser, opens the Policy file on a blank rule in the form. Try is a dry run: type a command and the verdict, the deciding rule and the effect of your draft show at once, with nothing executed and no audit entry written. Under it, Draft with an agent turns a description into a draft that you load into the editor; the agent never saves a rule. The primary button of Try is Draft rule. Policy file holds the editor with line numbers (YAML, or a form for one rule), the changes of the draft against the saved file as a diff, and the replay of the last 14 days. The views share one draft and stay built, so a rule typed in the editor is still there when you try it. Save policy is the primary button of the Policy file. It asks for the confirmation, keeps the old file as a version and re-pins it.

Query runs read-only SQL over the audit index. The header has Run (`Cmd Enter`) as the primary button, with Examples and Save query next to it. On the left, Views lists the tables and their columns, and a click inserts a name into the editor; Saved lists the queries kept in this browser. The result has its own header with the row count, Export CSV and Draft a rule. Both act on the ticked rows, or on all rows when none is ticked. A result of one text and one number column also offers a chart in a collapsed section.

Health has one primary button, Re-run doctor. Under the title, four numbers show the hook time at the median and at the 95th percentile (with the budget), the state of the audit chain and the search index. Below them the doctor lists its checks as rows, failures first, then warnings, then the checks that pass, each with a coloured dot and the word for its state. A fix is a command you copy and run yourself: the page never runs it. Under the checks, the diagnostic log shows its tail with the filters info, warn and error and a text filter. It holds ids and counts, never command text.

Settings is a list of five pages on the left (Appearance, Notifications, Approvals and security, Data and logs, About) with one form on the right, and the page is in the address (`#/settings?tab=about`). There is no Save button: a form saves a moment after your last edit and says "Saved". Every save goes through Enable changes and a confirmation that lists what changes, and a change that you decline goes back to the stored value, so the page never shows a value that is not saved. Appearance holds the display defaults (the time range and the language), the look (presets, mode, accent, branding) and the import and export of the theme file. Notifications has a Channels part and a Rules part, see [set up notifications](set-up-notifications.md). Approvals and security shows what the guard fixes and holds the idle time after which changes switch off. Data and logs shows where the audit log lives, sets the log level and holds the analyst access. About shows the Zaslon lockup, the version, how to update, who made it, the network claims with the page that checks each one, how releases are verified, where the files are and the licence. The version in the sidebar opens it.

The console is a dock under the page. `c`, the Console button in the bar at the bottom or the command palette toggles it, and it keeps its state in this browser. It shows the raw event, how the command parses, why the verdict came out as it did and the session's last hours for one call, and it has a small command line (`help`, `try`, `explain`, `rule`, `release`, `close`). Nothing in it writes. A click on a row elsewhere opens that call in the one side panel, which explains the decision and keeps its main action, Create rule, at the bottom edge; while the console is open, the click selects the call in the console instead.

Press `Cmd K` or `Ctrl K`, or the magnifier next to the name in the sidebar, to open the command palette. It jumps to a page, runs an action and searches: a word such as `force` or `kubernetes` finds rules, sessions and decisions that use it or a related word, and a decision opens its explanation. The bar at the bottom shows whether changes are on, whether the feed is live, the hook latency and the last event, and the keys of the page you are on. The sidebar ends with the state of the guard (green, amber or red from the doctor), the version, a link to these docs, the keyboard help and the light or dark look.

## Look at one project

The project of a call is the project directory in its audit entry, shown with your home folder as `~`. Open the Project chip in the filter row of Activity and pick a project: the list, the counts of the other chips, the chart and the export follow it. Sessions has a Project choice at the top, which keeps the sessions with a call in that project. The address holds the choice (`#/activity?project=...`, `#/sessions?project=...`, `#/search?q=...&project=...`), so you can bookmark a filtered view and open it again later. On Query, the `projects` view has one row per project, and `calls` and the other views have a `project` column:

```sql
SELECT project, calls, ask, deny FROM projects ORDER BY calls DESC
```

All of it is read-only. The pages change nothing until you allow changes.

## Allow changes

1. Switch on "Enable changes" in the bar at the bottom. This only arms the page. While it is on, the switch shows the time until the page turns it off again after idle time, and a strip over the page says so. A button that writes, pressed while changes are off, opens "Changes are off" with an "Enable changes" button and carries on with your action once they are on.
2. Make the change, for example approve a suggestion on Learn or save a rule.
3. Confirm with the system prompt that appears: Touch ID or your account password on macOS, polkit on Linux.

The same prompt protects the commands on the terminal, so a script cannot answer it for you. After a strong proof, further changes in a short window do not ask again. Every change is logged with `confirmed_by: ui`. What a change needs is described in [what a change needs](../explanation/dashboard-security.md#what-a-change-needs).

## Make a rule from a call

Hover over a row in Activity and press the rule icon, or open the row and press "Create rule" in the explanation. In the console, `rule here` does the same for the call it shows. The Rules page opens on the Policy file with a card "Rule from a call" and a draft in the editor.

1. Pick the verdict (allow, ask or deny), where the rule applies (this project or all projects) and how wide it matches: the exact shape, the sub-command or the whole program. Every pick drafts the rule again.
2. Read the draft in the editor. It has the program, the words and flags of the call, an intent and a reason in your language, and the examples that the policy format asks for. The try box already holds the command, and the replay shows how many of the last 14 days of calls the rule would change, with the list.
3. Edit the draft if you want, then press Save policy. Saving asks for the confirmation, keeps the old file as a version and re-pins it, like any other change to the policy.

The draft comes from the shape that the audit keeps, never from the text of the call, so it holds no secret and no operand. An allow names the whole command, so it needs a shape without variable parts. For a shape with variable parts, pick an ask or a deny rule, or make an approval under Approvals. A call that reaches the guard or its files, and a call that a deny stopped, offer no allow, and the card says why. The route is described in [the dashboard API](../reference/dashboard-api.md#rules-from-a-recorded-call).

## Set the language

Open Settings, Appearance, and pick English, Deutsch, Russian or the language of the system. The page and the sentences that the server words itself follow it: the Needs-you cards, the health notes, the reasons of the built-in rules. Codes, rule ids, paths and the output of commands stay as they are. The details are in [the dashboard API](../reference/dashboard-api.md#language).

## Export the log

Activity has one Export menu with "Spreadsheet (CSV)", "Lines of JSON (JSONL)" and "Verified bundle", each with a line that says what it is for. The toast after an export names the file, which carries the day, and the range, facets and search that were on. An export holds every event that the current search, facets and time range select, not only the rows on the screen, and the newest events come first. The page says so when the size cap cut the oldest rows off. The file holds what the audit log holds, so it has no command text and no secrets. The verified bundle is the exception in what it reads: it holds the entries as the log stores them, plus what someone else needs to check them offline, and it needs an anchor in the managed directory, see [share a verified audit excerpt](share-a-verified-audit-excerpt.md). The route and its limits are in [the dashboard API](../reference/dashboard-api.md).

## Set up notifications

Settings has a Notifications tab, see [set up notifications](set-up-notifications.md).
