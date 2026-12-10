import { existsSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { GROUP_INFO } from '../lib/docs-index.ts';
import { DOC_GROUPS, DOC_PAGES, type DocGroup } from './docs-map.ts';

// Astro runs with the site folder as working directory, in dev and in the bundled build alike.
const ROOT = resolve(process.cwd(), '..');

/** The sidebar label is the page's own level 1 heading, so docs/ stays the only place for it. */
function titleOf(source: string): string {
  const text = readFileSync(resolve(ROOT, source), 'utf8');
  return (/^# (.+)$/m.exec(text)?.[1]?.trim() ?? source).replace(/`/g, '');
}

interface SidebarLink {
  label: string;
  link: string;
}

function items(group: DocGroup): SidebarLink[] {
  const synced = DOC_PAGES.filter((page) => page.group === group && existsSync(resolve(ROOT, page.source))).map((page) => ({
    label: page.title ?? titleOf(page.source),
    link: `/${page.slug}/`,
  }));
  const info = GROUP_INFO.find((g) => g.group === group);
  const overview = info ? [{ label: `${group} overview`, link: `/docs/${info.slug}/` }] : [];
  const extra = group === 'Reference' ? [{ label: 'JSON Schemas', link: '/docs/reference/schema/' }] : [];
  return [...overview, ...synced, ...extra];
}

export const sidebar = [
  { label: 'Overview', link: '/docs/' },
  ...DOC_GROUPS.map((group) => ({ label: group, items: items(group) })),
];
