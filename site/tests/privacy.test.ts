import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';

const src = join(import.meta.dirname, '..', 'src');
const files = (dir: string): string[] =>
  readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (name === 'content') return [];
    return statSync(path).isDirectory() ? files(path) : [path];
  });
const code = files(src).filter((f) => /\.(astro|ts|css|js|mjs)$/.test(f));

describe('the site tracks nothing', () => {
  it('never reads or writes a cookie', () => {
    for (const file of code) expect(readFileSync(file, 'utf8'), file).not.toMatch(/document\.cookie/);
  });
  it('loads no script, style or font from another host', () => {
    const external = /(?:src|href)=["']https?:\/\/(?!(?:github\.com|www\.npmjs\.com)\b)/;
    const importing = /@import\s+url\(["']?https?:/;
    for (const file of code) {
      const text = readFileSync(file, 'utf8');
      expect(text, file).not.toMatch(importing);
      for (const line of text.split('\n'))
        if (/<(?:script|link)\b/.test(line)) expect(line, file).not.toMatch(external);
    }
  });
  it('knows no analytics or tag manager', () => {
    for (const file of code)
      expect(readFileSync(file, 'utf8'), file).not.toMatch(/googletagmanager|google-analytics|plausible|umami|hotjar/i);
  });
});
