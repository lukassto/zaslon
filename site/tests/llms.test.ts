import { existsSync, readFileSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { buildLlmsFiles } from '../scripts/build-llms.ts';
import { DOC_GROUPS, DOC_PAGES } from '../src/config/docs-map.ts';
import { SITE } from '../src/config/site.ts';
import { presentPages, preparePage } from '../src/lib/docs-pages.ts';
import { stripPlaceholderContact } from '../src/lib/docs-transform.ts';

const root = resolve(import.meta.dirname, '..', '..');
const files = buildLlmsFiles(root);
const byPath = new Map(files.map((f) => [f.path, f.content]));
const llms = byPath.get('llms.txt') ?? '';
const full = byPath.get('llms-full.txt') ?? '';
const present = presentPages(root, DOC_PAGES);
const prefix = `${SITE.origin}${SITE.base}/`;

describe('llms.txt', () => {
  it('has the structure of the specification: H1, blockquote, sections of links, Optional last', () => {
    const lines = llms.split('\n');
    expect(lines[0]).toBe(`# ${SITE.name}`);
    expect(lines[2]).toMatch(/^> .+/);
    const headings = lines.filter((l) => l.startsWith('## '));
    expect(headings.at(-1)).toBe('## Optional');
    for (const heading of headings.slice(0, -1)) expect(DOC_GROUPS as readonly string[]).toContain(heading.slice(3));
    expect(lines.filter((l) => l.startsWith('# '))).toHaveLength(1);
  });
  it('links only to Markdown copies that exist in the build output', () => {
    const links = [...llms.matchAll(/^- \[[^\]]+\]\((https:[^)]+)\)/gm)].map((m) => m[1]!);
    expect(links.length).toBe(present.length);
    for (const link of links) {
      expect(link.startsWith(prefix)).toBe(true);
      expect(link.endsWith('/index.md')).toBe(true);
      expect(byPath.has(link.slice(prefix.length)), link).toBe(true);
    }
  });
  it('does not contradict the repository llms.txt: same summary, same licence', () => {
    const rootSummary = /^> (.+)$/m.exec(readFileSync(join(root, 'llms.txt'), 'utf8'))?.[1];
    expect(llms).toContain(`> ${rootSummary}`);
    expect(llms).toMatch(/MIT/);
  });
  it('is deterministic', () => {
    expect(buildLlmsFiles(root)).toEqual(files);
  });
  it('leaves out pages whose source is missing', () => {
    const missing = DOC_PAGES.filter((p) => !existsSync(join(root, p.source)));
    for (const page of missing) expect(llms).not.toContain(page.slug);
  });
});

describe('llms-full.txt and the Markdown copies', () => {
  it('holds every published page with its title and canonical address, in docs-map order', () => {
    let at = 0;
    for (const page of present) {
      const { title } = preparePage(root, page);
      const marker = `# ${title}\n\nSource: ${prefix}${page.slug}/`;
      const found = full.indexOf(marker, at);
      expect(found, page.slug).toBeGreaterThanOrEqual(at);
      at = found;
    }
  });
  it('writes a clean Markdown copy per page with absolute links', () => {
    for (const page of present) {
      const copy = byPath.get(`${page.slug}/index.md`) ?? '';
      expect(copy.startsWith('# '), page.slug).toBe(true);
      expect(copy).not.toMatch(/\]\((?!https?:|#|mailto:)[^)]+\)/);
      expect(copy).not.toContain('project-domain');
    }
  });
  it('sends crawlers to the sitemap', () => {
    expect(byPath.get('robots.txt')).toContain(`Sitemap: ${prefix}sitemap-index.xml`);
  });
  it('publishes the licensing page', () => {
    expect(llms).toContain('[Licensing]');
    expect(byPath.has('docs/concepts/licensing/index.md')).toBe(true);
  });
});

describe('placeholder contact', () => {
  it('replaces a sentence with the placeholder domain and invents nothing', () => {
    const out = stripPlaceholderContact('Write to **licensing@\\<project-domain\\>** (placeholder: soon). Say who you are.');
    expect(out).toBe('Contact: see the repository. Say who you are.');
  });
  it('leaves other lines alone', () => {
    expect(stripPlaceholderContact('A line.\nAnother.')).toBe('A line.\nAnother.');
  });
});
