import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { join, posix, resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { DOC_PAGES } from '../src/config/docs-map.ts';
import { presentPages, preparePage } from '../src/lib/docs-pages.ts';
import { rewriteLinks } from '../src/lib/docs-transform.ts';
import { SITE } from '../src/config/site.ts';
import { FIGURES } from '../scripts/copy-brand.mjs';

const root = resolve(import.meta.dirname, '..', '..');
const present = presentPages(root, DOC_PAGES);
const ctx = { base: SITE.base, repoBlobUrl: SITE.repoBlobUrl, pages: present };

describe('docs map', () => {
  it('publishes only files that exist', () => {
    expect(present.length).toBe(DOC_PAGES.length);
  });
  it('has unique slugs', () => {
    expect(new Set(DOC_PAGES.map((p) => p.slug)).size).toBe(DOC_PAGES.length);
  });
  it('gives every page a title and a description', () => {
    for (const page of present) {
      const prepared = preparePage(root, page);
      expect(prepared.title, page.source).not.toBe('');
      if (page.source !== 'CHANGELOG.md') expect(prepared.description, page.source).not.toBe('');
    }
  });
});

describe('links of published pages', () => {
  const routes = new Set(present.map((p) => `${SITE.base}/${p.slug}/`));
  const copied = (file: string): boolean => FIGURES.includes(file) || /-(?:light|dark)\.svg$/.test(file);
  it('point to a published route, to GitHub or to a figure the build copies', () => {
    for (const page of present) {
      const body = rewriteLinks(preparePage(root, page).body, page.source, ctx);
      for (const [, target] of body.matchAll(/\]\(([^)\s]+)\)/g)) {
        if (/^(?:https?:|#|mailto:)/.test(target!)) continue;
        expect(routes.has(target!.split('#')[0]!), `${page.source}: ${target}`).toBe(true);
      }
      for (const [, file] of body.matchAll(new RegExp(`src="${SITE.base}/assets/([^"]+)"`, 'g'))) {
        expect(copied(file!), `${page.source}: ${file}`).toBe(true);
        expect(existsSync(join(root, 'assets', file!)), `${page.source}: ${file}`).toBe(true);
      }
    }
  });
  it('leave no relative src behind', () => {
    for (const page of present) {
      const body = rewriteLinks(preparePage(root, page).body, page.source, ctx);
      expect(body, page.source).not.toMatch(/src="\.\.?\//);
    }
  });
});

describe('links of published pages to other files of the repository', () => {
  it('never point to a file or folder that does not exist', () => {
    for (const page of present) {
      const body = preparePage(root, page).body;
      for (const [, target] of body.matchAll(/\]\(([^)\s]+)\)/g)) {
        if (/^(?:[a-z]+:|#|\/)/i.test(target!)) continue;
        const resolved = posix.normalize(posix.join(posix.dirname(page.source), target!.split('#')[0]!));
        expect(existsSync(join(root, resolved)), `${page.source}: ${target}`).toBe(true);
      }
    }
  });
});

describe('figures in published pages', () => {
  it('leave no Mermaid block: every diagram is a drawn SVG with a light and a dark version', () => {
    for (const page of present) expect(preparePage(root, page).body, page.source).not.toMatch(/^```mermaid/m);
  });
  it('come as pictures with a dark source and a light image that exist in assets/', () => {
    for (const page of present) {
      const body = preparePage(root, page).body;
      for (const [, dark] of body.matchAll(/srcset="(?:\.\.\/)+assets\/([^"]+)"/g)) {
        expect(existsSync(join(root, 'assets', dark!)), `${page.source}: ${dark}`).toBe(true);
        expect(existsSync(join(root, 'assets', dark!.replace('-dark.svg', '-light.svg'))), `${page.source}: ${dark}`).toBe(true);
      }
    }
  });
});

describe('approved figures', () => {
  it('every light and dark pair in assets/ is used by README.md or a docs page, and the pair is complete', () => {
    const dir = join(root, 'assets');
    const names = readdirSync(dir).filter((f) => f.endsWith('-dark.svg')).map((f) => f.replace('-dark.svg', ''));
    const texts = [readFileSync(join(root, 'README.md'), 'utf8'), ...present.map((p) => readFileSync(join(root, p.source), 'utf8'))].join('\n');
    for (const name of names) {
      expect(existsSync(join(dir, `${name}-light.svg`)), `${name}: light file`).toBe(true);
      expect(texts, `${name} is not used`).toContain(`assets/${name}-dark.svg`);
      expect(texts, `${name} has no light image`).toContain(`assets/${name}-light.svg`);
    }
  });
});
