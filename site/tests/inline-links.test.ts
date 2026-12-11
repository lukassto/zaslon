import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

const src = join(import.meta.dirname, '..', 'src');
const walk = (dir: string): string[] =>
  readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (name === 'content') return [];
    return statSync(path).isDirectory() ? walk(path) : [path];
  });

/** Every CSS rule of the site: `.css` files and the `<style>` blocks of Astro components. */
function rules(): { file: string; selector: string; body: string }[] {
  const out: { file: string; selector: string; body: string }[] = [];
  for (const file of walk(src).filter((f) => /\.(css|astro)$/.test(f))) {
    const text = readFileSync(file, 'utf8');
    const css = file.endsWith('.astro') ? [...text.matchAll(/<style[^>]*>([\s\S]*?)<\/style>/g)].map((m) => m[1] ?? '').join('\n') : text;
    for (const m of css.replace(/\/\*[\s\S]*?\*\//g, '').matchAll(/([^{}@]+)\{([^{}]*)\}/g)) {
      out.push({ file, selector: (m[1] ?? '').trim(), body: m[2] ?? '' });
    }
  }
  return out;
}

// A bare `a` rule in a component hits every link of that component, also the ones inside a sentence.
// That made the links of the docs overview break onto their own lines. Links get a class instead.
describe('links inside text stay inline', () => {
  it('has no bare `a` selector that changes display', () => {
    for (const rule of rules()) {
      for (const selector of rule.selector.split(',').map((s) => s.trim())) {
        const bare = /^(?:(?::global\([^)]*\)|p|li|td|dd|div|section|article|main|span)\s+)*a(?::[a-z-]+(?:\([^)]*\))?)*$/.test(selector) && !/\.|#|\[/.test(selector.replace(/\[[^\]]*\]/g, ''));
        const display = /(?:^|;|\s)display:\s*([a-z-]+)/.exec(rule.body)?.[1];
        if (bare && display !== undefined && !['inline', 'inline-block', 'contents', 'none'].includes(display)) {
          expect.fail(`${rule.file}: "${selector}" sets display: ${display} on every link of the component`);
        }
      }
    }
  });
  it('gives .text-link and the docs prose links an inline display', () => {
    for (const rule of rules()) {
      if (!/^\.text-link\s*$|^\.sl-markdown-content a:not/.test(rule.selector)) continue;
      const display = /(?:^|;|\s)display:\s*([a-z-]+)/.exec(rule.body)?.[1];
      if (display !== undefined) expect(['inline', 'inline-block'], `${rule.file}: ${rule.selector}`).toContain(display);
    }
  });
});
