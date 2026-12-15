import { existsSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { checkSite } from '../scripts/check-links.ts';

const dist = resolve(import.meta.dirname, '..', 'dist');

// Needs `pnpm build` first. Without a built site the check is skipped, the build script runs it as well.
describe.skipIf(!existsSync(join(dist, 'index.html')))('built site', () => {
  it('has no broken internal link, image or anchor', () => {
    expect(checkSite(dist)).toEqual([]);
  });
  it('serves a page for every docs group and the schema listing', () => {
    for (const path of ['docs', 'docs/tutorials', 'docs/concepts', 'docs/reference', 'docs/reference/schema'])
      expect(existsSync(join(dist, path, 'index.html')), path).toBe(true);
  });
  it('serves the JSON Schemas as downloads', () => {
    for (const file of ['policy-pack', 'policy-file', 'engine-config', 'config'])
      expect(existsSync(join(dist, 'docs', 'reference', 'schema', `${file}.schema.json`)), file).toBe(true);
  });
});
