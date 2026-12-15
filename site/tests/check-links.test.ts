import { mkdirSync, mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';
import { checkSite } from '../scripts/check-links.ts';

function site(pages: Record<string, string>): string {
  const dist = mkdtempSync(join(tmpdir(), 'zaslon-links-'));
  for (const [path, html] of Object.entries(pages)) {
    mkdirSync(join(dist, path, '..'), { recursive: true });
    writeFileSync(join(dist, path), html);
  }
  return dist;
}

describe('checkSite', () => {
  it('accepts links, relative links, anchors and files that exist', () => {
    const dist = site({
      'index.html': '<a href="/x/docs/">d</a><a href="/x/docs/#top">t</a><a href="https://example.test">e</a><img src="/x/a.svg">',
      'docs/index.html': '<h1 id="top">D</h1><a href="../">up</a><a href="#top">self</a>',
      'a.svg': '<svg/>',
    });
    expect(checkSite(dist, '/x')).toEqual([]);
  });
  it('reports a missing page, a missing anchor and a missing image', () => {
    const dist = site({
      'index.html': '<a href="/x/nope/">n</a><a href="/x/docs/#gone">g</a><img src="/x/missing.svg">',
      'docs/index.html': '<h1 id="top">D</h1>',
    });
    expect(checkSite(dist, '/x').map((p) => p.reason).sort()).toEqual(['no such anchor', 'no such page or file', 'no such page or file']);
  });
  it('reports a link outside the base path', () => {
    const dist = site({ 'index.html': '<a href="/other/">o</a>' });
    expect(checkSite(dist, '/x')[0]?.reason).toBe('outside the base path');
  });
});
