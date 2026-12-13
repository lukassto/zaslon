// Writes llms.txt, llms-full.txt, robots.txt and a Markdown copy of every published page into
// public/ (git-ignored), from docs-map, the one list of published pages. Run before every build.
import { mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { DOC_GROUPS, DOC_PAGES } from '../src/config/docs-map.ts';
import { SITE } from '../src/config/site.ts';
import { presentPages, preparePage } from '../src/lib/docs-pages.ts';
import { staticRoute } from '../src/lib/static-files.ts';
import { rewriteLinks } from '../src/lib/docs-transform.ts';
import { buildLlmsFull, buildLlmsTxt, buildRobots, markdownCopy, markdownPath, markdownUrl, summaryOf } from '../src/lib/llms.ts';
import type { LlmsContext, LlmsPage } from '../src/lib/llms.ts';

const siteDir = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const rootDir = resolve(siteDir, '..');
const publicDir = join(siteDir, 'public');

export interface LlmsFile {
  path: string;
  content: string;
}

/** Every generated file, relative to public/. Deterministic: the same sources give the same bytes. */
export function buildLlmsFiles(root: string = rootDir): LlmsFile[] {
  const present = presentPages(root, DOC_PAGES, (m) => { console.warn(`build-llms: ${m}`); });
  const ctx: LlmsContext = {
    name: SITE.name,
    summary: summaryOf(readFileSync(join(root, 'llms.txt'), 'utf8')),
    origin: SITE.origin,
    base: SITE.base,
    repoUrl: SITE.repoUrl,
    groups: DOC_GROUPS,
  };
  const links = { base: SITE.base, repoBlobUrl: SITE.repoBlobUrl, pages: present, route: (slug: string) => markdownUrl(ctx, slug), asset: (file: string) => `${SITE.origin}${SITE.base}/assets/${file}`, staticFile: (path: string) => staticRoute(`${SITE.origin}${SITE.base}`, path) };
  const pages: LlmsPage[] = present.map((page) => {
    const prepared = preparePage(root, page);
    return {
      slug: page.slug,
      title: prepared.title,
      description: prepared.description,
      group: page.group,
      optional: page.optional ?? false,
      body: rewriteLinks(prepared.body, page.source, links),
    };
  });
  return [
    { path: 'llms.txt', content: buildLlmsTxt(ctx, pages) },
    { path: 'llms-full.txt', content: buildLlmsFull(ctx, pages) },
    { path: 'robots.txt', content: buildRobots(ctx) },
    ...pages.map((page) => ({ path: markdownPath(page.slug), content: markdownCopy(page) })),
  ];
}

export function writeLlmsFiles(): number {
  rmSync(join(publicDir, 'docs'), { recursive: true, force: true });
  rmSync(join(publicDir, 'changelog'), { recursive: true, force: true });
  const files = buildLlmsFiles();
  for (const file of files) {
    const target = join(publicDir, file.path);
    mkdirSync(dirname(target), { recursive: true });
    writeFileSync(target, file.content);
  }
  return files.length;
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  console.log(`build-llms: ${writeLlmsFiles()} files written to public/`);
}
