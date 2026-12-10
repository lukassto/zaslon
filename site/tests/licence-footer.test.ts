import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { DOC_PAGES } from '../src/config/docs-map.ts';
import { SITE } from '../src/config/site.ts';

const src = resolve(import.meta.dirname, '..', 'src');
const walk = (dir: string): string[] =>
  readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (path === join(src, 'content')) return [];
    return statSync(path).isDirectory() ? walk(path) : [path];
  });
const own = walk(src).filter((f) => /\.(astro|ts|css)$/.test(f));

describe('licence wording on the site', () => {
  it('names the licence in the config', () => {
    expect(SITE.license).toBe('MIT');
  });
  it('has the footer text, the licence link and the llms.txt link', () => {
    const footer = readFileSync(join(src, 'components', 'Footer.astro'), 'utf8');
    expect(footer).toContain('Released under the MIT License.');
    expect(footer).toContain('SITE.licensePath');
    expect(footer).toContain('For AI agents: llms.txt');
  });
  it('publishes the licensing page in the Concepts group', () => {
    const page = DOC_PAGES.find((p) => `/${p.slug}/` === SITE.licensePath);
    expect(page?.source).toBe('docs/explanation/licensing.md');
    expect(page?.group).toBe('Concepts');
  });
  it('never describes Zaslon as source-available, noncommercial or PolyForm in the site code', () => {
    for (const file of own) {
      const text = readFileSync(file, 'utf8');
      expect(text, file).not.toMatch(/source-available|noncommercial|PolyForm|commercial licen[cs]e|needs a licen[cs]e/i);
    }
  });
});
