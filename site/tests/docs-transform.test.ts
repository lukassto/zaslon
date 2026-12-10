import { describe, expect, it, vi } from 'vitest';
import { describe as describeBody, firstSentence, frontmatter, readFrontmatter, themePictures, omitSections, rewriteLinks, splitTitle } from '../src/lib/docs-transform.ts';

const ctx = {
  base: '/x',
  repoBlobUrl: 'https://example.test/blob/main',
  pages: [{ source: 'docs/reference/format.md', slug: 'docs/reference/format' }],
};

describe('splitTitle', () => {
  it('takes the level 1 heading as title', () => {
    expect(splitTitle('# Hello\n\nBody', 'a.md')).toEqual({ title: 'Hello', body: '\nBody' });
  });
  it('skips a generated-file comment before the heading', () => {
    expect(splitTitle('<!-- Generated. -->\n\n# Hello\n\nBody', 'a.md')).toEqual({ title: 'Hello', body: '\nBody' });
  });
  it('skips front matter followed by a blank line, and reads the first heading', () => {
    expect(splitTitle('---\norder: 3\n---\n\n# Hello\n\nBody', 'a.md')).toEqual({ title: 'Hello', body: '\nBody' });
  });
  it('rejects a file without a heading', () => {
    expect(() => splitTitle('Body', 'a.md')).toThrow('a.md');
  });
});

describe('describe', () => {
  it('uses the first prose paragraph without markup', () => {
    expect(describeBody('| a |\n\nSee [the **docs**](x.md) now.\n\nMore')).toBe('See the docs now.');
  });
  it('cuts long text at a word boundary', () => {
    const text = describeBody('word '.repeat(80));
    expect(text.endsWith('...')).toBe(true);
    expect(text.length).toBeLessThanOrEqual(184);
  });
});

describe('omitSections', () => {
  const body = '## Keep\na\n## Drop\nb\n### Child\nc\n## After\nd';
  it('removes a section with its children', () => {
    expect(omitSections(body, ['Drop'], vi.fn())).toBe('## Keep\na\n## After\nd');
  });
  it('warns about a missing section', () => {
    const warn = vi.fn();
    expect(omitSections(body, ['Nope'], warn)).toBe(body);
    expect(warn).toHaveBeenCalledOnce();
  });
});

describe('rewriteLinks', () => {
  const from = 'docs/explanation/why.md';
  it('maps published pages to site routes and keeps the anchor', () => {
    expect(rewriteLinks('[f](../reference/format.md#x)', from, ctx)).toBe('[f](/x/docs/reference/format/#x)');
  });
  it('sends other repository files to GitHub', () => {
    expect(rewriteLinks('[a](../../AGENTS.md)', from, ctx)).toBe('[a](https://example.test/blob/main/AGENTS.md)');
  });
  it('leaves absolute, anchor and root links alone', () => {
    const text = '[a](https://a.test) [b](#c) [d](/e)';
    expect(rewriteLinks(text, from, ctx)).toBe(text);
  });
});

describe('assets in HTML images', () => {
  it('rewrites a relative path into assets/ to the site folder', () => {
    expect(rewriteLinks('<img src="../../assets/a.svg" alt="x">', 'docs/explanation/why.md', ctx)).toBe('<img src="/x/assets/a.svg" alt="x">');
  });
  it('can use an absolute address for the Markdown copies', () => {
    const out = rewriteLinks('<img src="../../assets/a.svg">', 'docs/explanation/why.md', { ...ctx, asset: (f) => `https://h.test/x/assets/${f}` });
    expect(out).toBe('<img src="https://h.test/x/assets/a.svg">');
  });
});

describe('frontmatter', () => {
  it('quotes values as JSON strings', () => {
    expect(frontmatter({ title: 'a: "b"' })).toBe('---\ntitle: "a: \\"b\\""\n---\n');
  });
});

describe('firstSentence', () => {
  it('takes the first sentence, also before a lowercase word', () => {
    expect(firstSentence('Every flag is listed. zaslon -h prints them.')).toBe('Every flag is listed.');
    expect(firstSentence('Runs a command. then stops.')).toBe('Runs a command.');
  });
  it('does not end at e.g. or i.e.', () => {
    expect(firstSentence('Things like a path, e.g. a secret file, are asked. Next.')).toBe('Things like a path, e.g. a secret file, are asked.');
  });
  it('turns a closing colon into a full stop and cuts long text at a word', () => {
    expect(firstSentence('The agent may run two commands:\n\n- a')).toBe('The agent may run two commands.');
    expect(firstSentence('word '.repeat(60)).endsWith('...')).toBe(true);
  });
});

describe('readFrontmatter', () => {
  it('reads simple fields and returns the rest', () => {
    expect(readFrontmatter('---\norder: 2\ntitle: "A"\n---\n# T\n')).toEqual({ fields: { order: '2', title: 'A' }, rest: '# T\n' });
  });
  it('leaves a file without front matter alone', () => {
    expect(readFrontmatter('# T\n')).toEqual({ fields: {}, rest: '# T\n' });
  });
});

describe('themePictures', () => {
  const picture = '<picture>\n  <source media="(prefers-color-scheme: dark)" srcset="/x/assets/a-dark.svg">\n  <img src="/x/assets/a-light.svg" alt="A chart" width="880">\n</picture>';
  it('turns a picture into a light and a dark image with one alt text', () => {
    const out = themePictures(picture);
    expect(out).not.toContain('<picture>');
    expect(out).not.toContain('\n');
    expect(out).toContain('class="pic-light" src="/x/assets/a-light.svg" alt="A chart" width="880"');
    expect(out).toContain('class="pic-dark" src="/x/assets/a-dark.svg" alt="" aria-hidden="true" width="880"');
    expect(out.match(/alt="A chart"/g)).toHaveLength(1);
  });
  it('leaves other HTML alone', () => {
    expect(themePictures('<img src="a.svg" alt="x">')).toBe('<img src="a.svg" alt="x">');
  });
  it('rewrites srcset paths of a picture like src paths', () => {
    const out = rewriteLinks('<picture><source media="(prefers-color-scheme: dark)" srcset="../../assets/a-dark.svg"></picture>', 'docs/explanation/why.md', ctx);
    expect(out).toContain('srcset="/x/assets/a-dark.svg"');
  });
});
