# zaslon-site

The website of Zaslon: landing page, documentation and changelog. It is an Astro and Starlight site and a standalone pnpm project (there is no Node workspace in this repository). It is private and never published to npm. Docs come from `../docs`, colours are the Zaslon palette of `../docs/brand.md` (dark first), Geist is self-hosted through Fontsource.

Status: local and experimental. Nothing here is deployed. `../.github/workflows/pages.yml` deploys from `main` only and only when the repository variable `PAGES_ENABLED` is `true`.

## Logo and favicon: new, not yet published

The site shows no logo: the header carries the text wordmark "Zaslon" in the system font and the landing page has no hero mark. Only two kinds of file in `public/brand/` come from the new mark that the owner approved and that is NOT in the public repository yet. When the new logo is released, replace them with the files from `assets/` and delete this notice.

| File | Used for |
| --- | --- |
| `favicon.v2.svg`, `favicon-16.v2.png`, `favicon-32.v2.png` | browser tab icon (versioned file names so caches cannot serve an older icon), the SVG is linked first, one colour (black on light, white on dark through `prefers-color-scheme` in the SVG, black in the PNGs), built from `10-stack-small.svg` |
| `social-preview.png` | `og:image` and `twitter:image` of shared links (1280 by 640), still shows the new logo |

## Commands

```sh
pnpm --dir site install --frozen-lockfile
pnpm --dir site build     # sync docs, llms files, copy figures, astro check, build, Pagefind
pnpm --dir site dev       # dev server on port 4173
pnpm --dir site preview   # serves dist on port 4173, open http://localhost:4173/zaslon/
pnpm --dir site test      # Vitest: docs transform, docs map and links, llms files, evidence numbers, brand files, licence wording, inline links, tutorials discovery, link checker
pnpm --dir site check:links  # every internal link, image and anchor of dist resolves (the build runs it)
pnpm --dir site qa        # headless crawl of dist, dark and light, desktop and phone (needs a Chromium)
```

## Where things live

| Path | Role |
| --- | --- |
| `src/config/site.ts` | Name, tagline, URLs and the base path `/zaslon`. |
| `src/config/docs-map.ts` | Which files are published, under which slug and group. Missing sources are skipped with a warning. |
| `src/data/askrate.ts`, `src/components/landing/AskRateChart.astro` | The ask-rate chart of the landing page as an inline SVG on the site tokens. Curves and bands are those of `assets/why-ask-rate-*.svg`, checked by `tests/askrate.test.ts`. |
| `scripts/sync-docs.ts` | Copies the published pages into the git-ignored content collection: title from the H1 (a generated-file comment before it is dropped), links and `assets/` images rewritten. |
| `scripts/build-llms.ts`, `src/lib/llms.ts` | `llms.txt`, `llms-full.txt`, `robots.txt` and a Markdown copy of every page. The summary line is read from the repository's `llms.txt`. |
| `scripts/copy-brand.mjs` | Copies the documentation figures from `../assets` into `public/assets` and the JSON Schemas of `../docs/reference/schema` into `public/docs/reference/schema` (both git-ignored). |
| `assets/*-dark.svg`, `assets/*-light.svg` | The drawn figures of the docs. Pages use a `<picture>` (GitHub shows the system scheme); the sync turns it into two images that follow the site's theme toggle (`themePictures`). There is no Mermaid step any more. |
| `docs/tutorials/` | Tutorials are found by scanning the folder. Order: the list under `## Tutorials` in `docs/README.md` (the one place for it), unlisted files after it by file name; a test fails for an unlisted file. No front matter in repository docs: if a file has one, the sync skips it. The slug drops the prefix. No other file needs a change. |
| `src/lib/docs-index.ts`, `src/pages/docs/` | Overview pages: `/docs/` and one per group (`[group]/index.astro`), each entry with the first sentence of its page, and the JSON Schema listing. |
| `scripts/check-links.ts`, `scripts/qa-site.mjs` | Link, anchor and layout checks of the built site. |
| `src/data/landing.ts`, `src/data/evidence.ts` | Landing copy and the held-out numbers. `tests/evidence.test.ts` checks them against `docs/explanation/evidence.md` and `README.md`. |
| `CLAIMS.md` | Every claim on the landing page with its source file. |

## Rules for the landing page

All text is true and in the present tense. No roadmap, no future plans, no numbers that are not in `docs/` or `README.md`, no private corpus content. The install block shows the four verified steps of the README and never a pipe into a shell.
