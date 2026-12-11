// Headless QA of the built site (run `pnpm build` first, then `pnpm qa`). Serves dist under the base
// path, opens every page in dark and light at desktop and phone width and reports layout problems:
// failed requests, console errors, images that did not load, horizontal overflow, links inside text
// that render as blocks, Mermaid left as code, front matter or raw Markdown in the body, missing
// title or a second H1, a docs page missing from its own sidebar. Needs playwright-core and a Chromium
// (set CHROMIUM_PATH, or install one with playwright). Not part of `pnpm test`: it is slow.
import { createServer } from 'node:http';
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, extname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const siteDir = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const dist = join(siteDir, 'dist');
const BASE = '/zaslon';
const require = createRequire(join(siteDir, 'package.json'));
const { chromium } = require('playwright-core');

const TYPES = { '.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript', '.svg': 'image/svg+xml', '.json': 'application/json', '.png': 'image/png', '.woff2': 'font/woff2', '.txt': 'text/plain', '.md': 'text/markdown', '.xml': 'application/xml' };

function serve() {
  const server = createServer((req, res) => {
    const path = decodeURIComponent((req.url ?? '/').split('?')[0]);
    if (!path.startsWith(`${BASE}/`) && path !== BASE) { res.writeHead(404).end('outside base'); return; }
    const rel = path.slice(BASE.length).replace(/^\/+/, '');
    const candidates = [join(dist, rel), join(dist, rel, 'index.html')];
    const file = candidates.find((f) => existsSync(f) && statSync(f).isFile());
    if (!file) { res.writeHead(404).end('not found'); return; }
    res.writeHead(200, { 'content-type': TYPES[extname(file)] ?? 'application/octet-stream' }).end(readFileSync(file));
  });
  return new Promise((ok) => server.listen(0, () => ok(server)));
}

const walk = (dir) => readdirSync(dir).flatMap((n) => (statSync(join(dir, n)).isDirectory() ? walk(join(dir, n)) : [join(dir, n)]));
const pages = walk(dist)
  .filter((f) => f.endsWith('index.html') && !f.includes('/pagefind/'))
  .map((f) => `${BASE}/${f.slice(dist.length + 1).replace(/index\.html$/, '')}`)
  .filter((p) => p !== `${BASE}/404/`)
  .sort();

/* Runs in the page. Returns a list of problem strings. */
function inspect() {
  const out = [];
  const vw = window.innerWidth;
  if (document.documentElement.scrollWidth > vw + 1) out.push(`page scrolls sideways (${document.documentElement.scrollWidth} > ${vw})`);
  const scrolls = (el) => { for (let n = el.parentElement; n; n = n.parentElement) { const o = getComputedStyle(n).overflowX; if (o === 'auto' || o === 'scroll' || o === 'hidden' || o === 'clip') return true; } return false; };
  const wide = [];
  for (const el of document.querySelectorAll('main *')) {
    const r = el.getBoundingClientRect();
    if (r.width > 0 && r.right > vw + 1 && !scrolls(el)) wide.push(`${el.tagName.toLowerCase()}.${String(el.className).split(' ')[0]}`);
  }
  if (wide.length) out.push(`wider than the window and not scrollable: ${[...new Set(wide)].slice(0, 4).join(', ')}`);
  for (const img of document.querySelectorAll('img')) if (!(img.complete && img.naturalWidth > 0)) out.push(`image did not load: ${img.getAttribute('src')}`);
  const main = document.querySelector('main') ?? document.body;
  for (const a of main.querySelectorAll('p a, li a, td a, dd a')) {
    const d = getComputedStyle(a).display;
    const host = a.parentElement;
    const own = [...host.childNodes].filter((n) => n.nodeType === 3 && n.textContent.trim() !== '').length;
    if (own > 0 && !['inline', 'inline-block', 'contents'].includes(d)) out.push(`link renders as ${d} inside text: "${a.textContent.trim().slice(0, 30)}"`);
  }
  const h1 = [...main.querySelectorAll('h1')].filter((h) => h.getClientRects().length > 0 && getComputedStyle(h).visibility !== 'hidden').length;
  if (h1 !== 1) out.push(`${h1} visible h1 elements`);
  if (!document.title.trim() || /[`#]|undefined/.test(document.title)) out.push(`odd title: "${document.title}"`);
  const copy = main.cloneNode(true);
  copy.querySelectorAll('pre, code, script, style').forEach((n) => n.remove());
  const text = copy.textContent;
  if (/^\s*---\s*$/m.test(text) && /title:|editUrl:/.test(text)) out.push('front matter in the body');
  if (/\]\([^)]+\)|^```|<!--|\{\/\*/m.test(text)) out.push('raw Markdown or comment in the body');
  if (main.querySelector('pre code.language-mermaid, pre[data-language="mermaid"]') || /^(flowchart|sequenceDiagram|graph) /m.test([...main.querySelectorAll('pre')].map((p) => p.textContent).join('\n'))) out.push('Mermaid source shown as code');
  const side = document.querySelector('nav.sidebar, .sidebar-content');
  if (side && !side.querySelector('[aria-current="page"]') && location.pathname.includes('/docs/')) out.push('page is not marked in the sidebar');
  return out;
}

const server = await serve();
const origin = `http://localhost:${server.address().port}`;
const browser = await chromium.launch(process.env.CHROMIUM_PATH ? { executablePath: process.env.CHROMIUM_PATH } : {});
const shotDir = process.argv.includes('--shots') ? process.argv[process.argv.indexOf('--shots') + 1] : undefined;
const shotPages = new Set(['/', '/docs/', '/docs/reference/', '/docs/reference/cli/', '/docs/reference/policy/', '/docs/concepts/how-it-works/', '/docs/tutorials/', '/docs/tutorials/first-ask/', '/docs/concepts/', '/docs/agents/', '/docs/concepts/evidence/', '/docs/concepts/untrusted-content/', '/docs/concepts/architecture/']);
let failures = 0;
for (const [width, height] of [[1440, 900], [390, 844]]) {
  for (const theme of ['dark', 'light']) {
    const ctx = await browser.newContext({ viewport: { width, height } });
    await ctx.addInitScript((t) => { try { localStorage.setItem('starlight-theme', t); } catch {} }, theme);
    for (const path of pages) {
      const page = await ctx.newPage();
      const problems = [];
      page.on('pageerror', (e) => problems.push(`script error: ${e.message}`));
      page.on('console', (m) => { if (m.type() === 'error') problems.push(`console error: ${m.text().slice(0, 120)}`); });
      page.on('requestfailed', (r) => problems.push(`request failed: ${r.url()}`));
      page.on('response', (r) => { if (r.status() >= 400) problems.push(`HTTP ${r.status()}: ${r.url()}`); });
      await page.goto(origin + path, { waitUntil: 'load' });
      await page.waitForTimeout(150);
      problems.push(...(await page.evaluate(inspect)));
      if (shotDir && shotPages.has(path.slice(BASE.length))) {
        const name = (path.slice(BASE.length).replace(/\//g, '_') || '_') + `-${theme}-${width}.png`;
        await page.screenshot({ path: join(shotDir, name), fullPage: true });
      }
      if (problems.length) { failures += problems.length; console.log(`${width}px ${theme} ${path}\n  - ${[...new Set(problems)].join('\n  - ')}`); }
      await page.close();
    }
    await ctx.close();
  }
}
await browser.close();
server.close();
console.log(`qa-site: ${pages.length} pages x 4 views, ${failures} problem(s)`);
process.exit(failures > 0 ? 1 : 0);
