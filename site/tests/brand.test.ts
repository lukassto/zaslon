import { existsSync, readFileSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { BRAND, SOCIAL_CARD } from '../src/config/brand.ts';

const site = resolve(import.meta.dirname, '..');

describe('brand files', () => {
  it('has every logo file the site names in public/brand', () => {
    const files = [BRAND.favicon, BRAND.favicon16, BRAND.favicon32, 'social-preview.png'];
    for (const file of files) expect(existsSync(join(site, 'public', 'brand', file)), file).toBe(true);
  });
  it('has a social preview of the stated size', () => {
    const png = readFileSync(join(site, 'public', 'brand', 'social-preview.png'));
    expect(SOCIAL_CARD.file.endsWith('social-preview.png')).toBe(true);
    expect(png.readUInt32BE(16)).toBe(SOCIAL_CARD.width);
    expect(png.readUInt32BE(20)).toBe(SOCIAL_CARD.height);
  });
  it('has a one-colour favicon: black on light, white on dark, no Orchid', () => {
    const svg = readFileSync(join(site, 'public', 'brand', BRAND.favicon), 'utf8');
    expect(svg).toContain('prefers-color-scheme:dark');
    expect(svg).toContain('#000');
    expect(svg).toContain('#fff');
    expect(svg).not.toMatch(/#(?:b923ff|c65bff)/i);
  });
  it('shows no logo image on the site pages', () => {
    for (const file of ['components/landing/Hero.astro', 'brand/Wordmark.astro', 'components/SiteTitle.astro'])
      expect(readFileSync(join(site, 'src', file), 'utf8'), file).not.toMatch(/<img\b/);
  });
  it('uses the palette of docs/brand.md', () => {
    const css = readFileSync(join(site, 'src', 'styles', 'palette.css'), 'utf8');
    for (const hex of ['#0d1117', '#b923ff', '#f4f3f8', '#14181f', '#ccff00']) expect(css).toContain(hex);
  });
});
