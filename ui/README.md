# Dashboard front end

The front end of the dashboard: plain ES modules and plain CSS, no build step in the shipped files. A Go server embeds the committed files with `go:embed`. Node and pnpm are only used to generate tokens and to check the code, and nothing under `node_modules` ships.

## Served by Go

`embed.go` in this folder embeds the files that ship and `zaslon-ui` serves exactly those, except the `contract` folder. The one `go:embed` line is the only list: a folder or entry file that the pages add joins it, and nothing else changes. The server adds the theme sheet to `index.html` when it serves it. The page holds no secret: the session key comes in the fragment of the redirect after the ticket exchange, `main.js` keeps it in `sessionStorage`, and every API request sends it as `X-Zaslon-CSRF`. The API contract is in `contract/`, see [the dashboard API](../docs/reference/dashboard-api.md).

## Layout

| Path | What it is |
|---|---|
| `tokens/*.tokens.json` | Design tokens in the DTCG 2025.10 format. The only hand-edited source of values. |
| `css/tokens.css`, `tokens.manifest.json` | Generated from the tokens and committed. `pnpm tokens:check` fails when they differ from a fresh build. |
| `css/layers.css`, `base.css`, `motion.css` | Layer order (`tokens, base, components, utilities`), element defaults, keyframes and the motion modes. |
| `components/<name>/` | One folder per component: `<name>.js`, `<name>.css`, `index.js`. |
| `api/admin.js`, `api/fake-admin.js` | The admin routes of `contract/api.v1.schema.json` behind one interface, the HTTP client and a fake server that the page tests run against. |
| `brand/` | The brand files the pages show, copied byte for byte from `assets/` (a Go test compares them). The About page paints the lockup as a mask in the text colour, so one file is white in dark and black in light. |
| `lib/` | DOM construction (`h`, `s`), the clock, motion mode, key helpers and formatting. |
| `manifest.js` | The closed catalogue: every component with its variants, states, parts and a sample. |
| `index.js` | The entry for pages: `ui.Button({ label: 'Save' })`. |
| `api/` | The one client for the server: the `Api` interface and HTTP client over the dashboard API contract (`api.js`, `compose.js`), the wire shapes and view models (`types.js`, `contract.js`) and a deterministic fake server that answers the contract's routes (`fake-server.js`). |
| `app/` | The frame around the pages: router, page registry (each page has a nav group and the key hints of its status bar), the chrome (sidebar, status bar, write banner), the console dock under the page, the explain drawer (the one side panel), command palette, keyboard, the write guard and the Needs-you store. |
| `pages/` | One module per page (`render(ctx)`), composed from catalogue components only. No CSS of their own. They take everything else from the `AppContext` (`app/context.js`): the APIs, the write guard, toasts, the theme and the route parameters. Pages: Overview, Approvals, Activity, Sessions, Rules, Learn, Query, Health, Settings. Health has one primary action, Re-run doctor, four numbers in a `StatRow` and the doctor as hairline rows with a pip. Settings is a column of sub-pages (`Tabs` with `dir: 'column'`: Appearance, Notifications, Approvals and security, Data and logs, About) and no Save button: a form saves itself after the last edit (`lib/autosave.js`), through `guard.ask` with the list of what changes, and a declined or failed save puts the stored value back. Old `?tab=general`, `theme`, `approvals` and `notify` addresses land on the sub-page that holds them. A page with views keeps the open one in the address (`?tab=`), and a page can replace its header with `ctx.setHeader` to carry its one primary action: Rules does that per view and for the page of one rule (`?open=`), Query for Run. Search is the command palette (`Cmd K`), not a page: an old `#/search?q=` address is replaced by the start page and opens the palette with the words. |
| `index.html`, `main.js` | The entry: loads the stylesheets, picks the server or, with `?fake`, the fake API, and starts the app. |
| `gallery/` | A static page that renders every component, variant and state in every theme. |
| `test/` | Unit tests (`node --test` with happy-dom) and the lint fixtures. |

## Tokens

Three tiers. Primitives (`--p-*`, only inside `tokens.css`) hold the raw values: the website palette, sizes and weights. Semantic tokens say what a value is for: `--c-*` colour roles (`--c-bg`, `--c-surface`, `--c-sunken`, `--c-border`, `--c-text`, `--c-allow`, `--c-ask`, `--c-deny` and their tints), `--sp-4` to `--sp-48` space (4, 8, 12, 16, 24, 32, 48), `--fs-12` to `--fs-28` type (12, 13, 14, 16, 22, 28), `--fw-400/500/600`, `--r-6/8/12/pill` radius (`--r-bar` is 0: bars in charts have square tops), `--sz-*` sizes (`--sz-control` 32 px, `--sz-control-sm` 28 px, `--sz-statusbar`, `--sz-sidebar`), and `--lh-*`, `--ls-*`, `--ff-*`, `--sh-*`, `--cp-*`, `--z-*`, `--dur-*`, `--ease-*`, `--bw-*`, `--op-*`. Component roles (`--cmp-*`) are the third tier: they are the only way the accent reaches a component, so the accent stays at the places the design allows (primary button, focus ring, tab indicator, switch, check box, the count of decisions that wait). `--c-signal` (lime) is for that count only. Component-local `--_name` custom properties carry values a script computes. The type is the system font stack with the website's sizes and colours; no font file ships.

Themes swap the semantic colours: `:root` and `[data-theme="dark"]`, `[data-theme="light"]` and the custom example `harbor-light` and `harbor-dark`. Density (`data-density`) and motion (`data-motion`: `full`, `reduced`, `off`) swap their own tokens. Components never read a primitive, never read `--c-accent` or `--c-signal`, and never branch on the theme.

Values that DTCG has no type for (shadows, easings, `color-mix()` tints, clip paths, `em` letter spacing) are CSS fragments marked with `"$extensions": { "zaslon.css": true }`. Tints that depend on theme colours live in `derived.tokens.json` and are declared again inside every theme block.

Scripts hand a dynamic value to CSS through a component-local custom property (`setLocal(el, 'grow', 3)` and `flex-grow: var(--_grow)`). Nothing sets `element.style.x`.

## The catalogue

Pages create DOM only through `ui.*`. A component takes plain props, no `class`, `style` or `attrs`. Variants and states are data attributes (`data-variant`, `data-size`, `[data-state~="open"]`), and the frozen maps in the component file are the single source for the types, the CSS, the gallery and the tests. A new component needs a proposal that names two usages, and an entry in `manifest.js` in the same change.

The frame is a small set of components. `Shell` holds the sidebar, the view with one `PageHeader` (title, one-line subtitle, one primary action, ghost actions or a `⋯` menu) and the thin `StatusBar` at the bottom. The console is a dock under the view: it grows to a fixed height, the page above gets shorter, and `c`, the status bar button or the palette toggles it. One `Drawer` is the only side panel (the explain drawer: its main action sits in a bar at the bottom edge). The status bar owns the write switch (read-only or enable changes), the live state, the hook latency, the last event, the key hints of the current page and the console toggle. While changes are on, a `Banner` says so at the bottom edge of the view. `Button` is the only button: `variant` is `primary`, `secondary`, `ghost` or `danger`, `size` is `md` or `sm`, and `loading` shows a spinner. A button that writes passes `write: true`; while changes are off its click opens the "Changes are off" dialog, and the action resumes once the person enables them (`lib/writegate.js` connects the catalogue to the app's guard). There is no padlock glyph.

## Checks

`pnpm --dir ui gallery` serves this folder on 127.0.0.1: `/gallery/` is the component gallery and `/index.html?fake` is the whole dashboard on the fake API, so it runs without a server.

`node scripts/smoke.mjs` is a browser smoke test for a developer machine, not for CI. It builds both binaries, seeds a throwaway home through the real hook, starts the real `zaslon-ui`, visits every page in English, German and Russian in headless Chromium and fails on a console error, a page error or a failed request. It needs `playwright-core`: set `ZASLON_SMOKE_PLAYWRIGHT` to the `package.json` of an install that has it, and without it the script skips with a message. `ZASLON_SMOKE_CHROMIUM`, `ZASLON_SMOKE_OUT` and `ZASLON_SMOKE_URL` (a dashboard that already runs, for example the fake one) are optional.

`make ui-check` runs `pnpm --dir ui run check`: token drift, stylelint, ESLint, `tsc --checkJs` and the tests. Run `pnpm --dir ui install --frozen-lockfile` first. `pnpm --dir ui gallery` serves the gallery on 127.0.0.1.

- stylelint: no raw colour, length or time outside `tokens.css`, no primitive and no accent or signal token in a component stylesheet (use the `--cmp-*` role), logical properties only, `z-<block>` class names, layer names, the three page-level breakpoints (980, 760 and 560 px; components use container queries).
- ESLint: no raw values, no `style` writes, no markup strings, no interactive elements outside the catalogue, file and function size limits. Inline `eslint-disable` comments are ignored.
- Text: pages, the app shell and component defaults hold no user-visible string. A text is a key in `i18n/en.json` read with `t('area.name', { params })`, and the ESLint rule `i18n/no-raw-text` flags the rest. Codes (verdicts, kinds, rule ids, commands, paths, SQL) stay codes and are never in the catalogue as sentences. `pnpm run i18n:check` also fails on a key that `t()` asks for but `en.json` lacks, and on a key nothing uses; a key built as ``t(`area.${code}`)`` counts as used by every key under its prefix. `?fake&lang=pseudo` shows every catalogue text accented and padded, so leftover English is easy to see. `de.json` and `ru.json` hold every key (the check runs `--strict`, so a missing key fails), with the plural forms each language needs (Russian: one, few, many, other). `scripts/glossary.json` fixes the agreed terms per language (for example Session, Genehmigung, Freigabe, одобрение, допуск) and the check fails a translation that drifts from them; a text never starts with a space, the gap belongs to the layout.
- Tests: every component renders for every variant and state inside the catalogue, behaviour and keyboard paths, the Needs-you queue and its paging on a fake clock, the stylesheet rules (one owner per block, declared parts, token use, accent roles read by their owner components only) and the lint configs against fixtures that must pass or fail.

## Licences

Everything that ships is written here. The tools run during development only: ESLint, stylelint and plugins, Style Dictionary, PostCSS, TypeScript and happy-dom are MIT, BSD, ISC or Apache-2.0. Transitive dev-only packages also carry 0BSD (tslib), BlueOak-1.0.0 (glob and friends), CC0-1.0 (mdn-data), MIT-0 and PSF-2.0 (argparse). No package with a copyleft licence is installed. Fonts are system stacks.
