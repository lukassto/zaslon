// Checks the built site: every internal link, image and anchor must resolve. Run after `astro build`
// (the build script does) and by tests/built-site.test.ts. Exit code 1 lists every problem.
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, join, posix, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { SITE } from '../src/config/site.ts';

const siteDir = resolve(dirname(fileURLToPath(import.meta.url)), '..');

const walk = (dir: string): string[] =>
  readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? walk(path) : [path];
  });

const decode = (text: string): string => text.replace(/&amp;/g, '&').replace(/&quot;/g, '"').replace(/&#39;/g, "'");

/** The file that serves a site path (no base, no hash), or undefined. */
function fileFor(dist: string, path: string): string | undefined {
  const clean = decodeURIComponent(path.replace(/^\/+/, ''));
  const candidates = [join(dist, clean), join(dist, clean, 'index.html'), join(dist, `${clean}.html`)];
  return candidates.find((file) => existsSync(file) && statSync(file).isFile());
}

export interface LinkProblem {
  page: string;
  target: string;
  reason: string;
}

export function checkSite(dist: string = join(siteDir, 'dist'), base: string = SITE.base): LinkProblem[] {
  const pages = walk(dist).filter((file) => file.endsWith('.html'));
  const ids = new Map<string, Set<string>>();
  const html = new Map<string, string>();
  for (const file of pages) {
    const text = readFileSync(file, 'utf8');
    html.set(file, text);
    ids.set(file, new Set([...text.matchAll(/\sid="([^"]+)"/g)].map((m) => decode(m[1] ?? ''))));
  }
  const problems: LinkProblem[] = [];
  for (const [file, text] of html) {
    const page = `/${posix.relative(dist, file.split('\\').join('/'))}`;
    const pageUrl = `${base}/${posix.relative(dist, file).replace(/index\.html$/, '')}`;
    // Search results and the client-side index are built by Pagefind, not part of the check.
    if (page.startsWith('/pagefind/')) continue;
    const refs = [...text.matchAll(/<(?:a|img|link|source)\b[^>]*?\s(?:href|src)="([^"]*)"/g)].map((m) => decode(m[1] ?? ''));
    for (const ref of refs) {
      if (ref === '' || /^(?:[a-z][a-z0-9+.-]*:|\/\/)/i.test(ref)) continue;
      const [rawPath = '', hash] = ref.split('#') as [string, string | undefined];
      const absolute = rawPath === '' ? pageUrl : rawPath.startsWith('/') ? rawPath : posix.join(posix.dirname(`${pageUrl}x`), rawPath);
      if (!absolute.startsWith(`${base}/`) && absolute !== base) {
        problems.push({ page, target: ref, reason: 'outside the base path' });
        continue;
      }
      const target = fileFor(dist, absolute.slice(base.length));
      if (target === undefined) {
        problems.push({ page, target: ref, reason: 'no such page or file' });
        continue;
      }
      if (hash && target.endsWith('.html') && !ids.get(target)?.has(decodeURIComponent(hash))) {
        problems.push({ page, target: ref, reason: 'no such anchor' });
      }
    }
  }
  return problems;
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const problems = checkSite();
  for (const p of problems) console.error(`check-links: ${p.page}: ${p.target} (${p.reason})`);
  if (problems.length > 0) {
    console.error(`check-links: ${problems.length} problem(s)`);
    process.exit(1);
  }
  console.log('check-links: every internal link, image and anchor resolves');
}
