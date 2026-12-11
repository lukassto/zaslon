import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import type { DocPage } from '../config/docs-map.ts';
import { describe, omitSections, splitTitle, stripPlaceholderContact } from './docs-transform.ts';

export interface PreparedPage {
  page: DocPage;
  title: string;
  description: string;
  /** The body with the content rules applied, links not yet rewritten. */
  body: string;
}

/** The published pages whose source exists. The one list that the site pages, the sidebar and llms.txt share. */
export function presentPages(rootDir: string, pages: readonly DocPage[], warn: (m: string) => void = () => undefined): DocPage[] {
  const present = pages.filter((page) => existsSync(join(rootDir, page.source)));
  for (const page of pages) if (!present.includes(page)) warn(`${page.source} does not exist, skipped`);
  return present;
}

/** Reads a source file and applies the content rules that sync-docs and the llms files share. */
export function preparePage(rootDir: string, page: DocPage, warn: (m: string) => void = () => undefined): PreparedPage {
  const raw = readFileSync(join(rootDir, page.source), 'utf8');
  const { title, body } = splitTitle(raw, page.source);
  const kept = stripPlaceholderContact(omitSections(body, page.omitSections ?? [], (m) => { warn(`${page.source}: ${m}`); }));
  return { page, title: (page.title ?? title).replace(/`/g, ''), description: describe(kept), body: kept };
}
