import { mkdirSync, mkdtempSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { discoverTutorials, listedTutorials } from '../src/config/docs-map.ts';

function repo(files: string[], listed: string[]): string {
  const root = mkdtempSync(join(tmpdir(), 'zaslon-tut-'));
  mkdirSync(join(root, 'docs', 'tutorials'), { recursive: true });
  for (const name of files) writeFileSync(join(root, 'docs', 'tutorials', name), '# T\n');
  const list = listed.map((n) => `- [${n}](tutorials/${n}): text.`).join('\n');
  writeFileSync(join(root, 'docs', 'README.md'), `# Documentation\n\n## Tutorials\n\n${list}\n\n## Explanation\n\n- [X](explanation/x.md): y.\n`);
  return root;
}

describe('discoverTutorials', () => {
  it('follows the order of the Tutorials list in docs/README.md and skips README.md', () => {
    const root = repo(['b.md', 'a.md', 'c.md', 'README.md'], ['c.md', 'a.md', 'b.md']);
    expect(discoverTutorials(root).map((p) => p.slug)).toEqual(['docs/tutorials/c', 'docs/tutorials/a', 'docs/tutorials/b']);
  });
  it('puts a tutorial that the list does not name after the listed ones, by file name', () => {
    const root = repo(['z.md', 'y.md', 'a.md'], ['a.md']);
    expect(discoverTutorials(root).map((p) => p.slug)).toEqual(['docs/tutorials/a', 'docs/tutorials/y', 'docs/tutorials/z']);
  });
  it('ignores a listed file that does not exist', () => {
    const root = repo(['a.md'], ['gone.md', 'a.md']);
    expect(discoverTutorials(root).map((p) => p.slug)).toEqual(['docs/tutorials/a']);
  });
  it('returns nothing when the folder is missing', () => {
    expect(discoverTutorials('/nonexistent-zaslon-root')).toEqual([]);
  });
});

describe('the real tutorials', () => {
  const root = resolve(import.meta.dirname, '..', '..');
  it('are all named in the Tutorials list of docs/README.md, which is the one place for their order', () => {
    const files = readdirSync(join(root, 'docs', 'tutorials')).filter((n) => n.endsWith('.md') && n.toLowerCase() !== 'readme.md');
    const listed = listedTutorials(root);
    for (const file of files) expect(listed, `${file} is missing from the "## Tutorials" list of docs/README.md`).toContain(file);
  });
  it('start with a level 1 heading and carry no front matter', () => {
    const dir = join(root, 'docs', 'tutorials');
    for (const file of readdirSync(dir).filter((n) => n.endsWith('.md'))) {
      expect(readFileSync(join(dir, file), 'utf8').startsWith('# '), file).toBe(true);
    }
  });
});
