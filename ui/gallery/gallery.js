// Static gallery: every component, variant and state of the manifest, once per theme. Development only, not shipped.
import { MANIFEST } from '../manifest.js';
import { ui } from '../index.js';
import { readManifestThemes } from './themes.js';

const BASE_SHEETS = ['css/layers.css', 'css/tokens.css', 'css/base.css', 'css/motion.css'];
/** Components whose tiles need the full row or a fixed height to show their overlay or dock geometry. */
const WIDE = new Set(['shell', 'console', 'needstack', 'palette', 'dialog', 'feed', 'formrow', 'breakdown', 'table', 'datagrid', 'editor', 'themepreview', 'statrow', 'hostrow', 'grantrow', 'needrow', 'hourbars']);
const TALL = new Set(['drawer', 'toast']);

/** @param {string} href */
function loadSheet(href) {
  const link = document.createElement('link');
  link.rel = 'stylesheet';
  link.href = new URL(`../${href}`, import.meta.url).href;
  document.head.appendChild(link);
}

/**
 * @param {import('../manifest.js').Entry} entry
 * @returns {{ label: string, props: Record<string, unknown> }[]}
 */
function variantsOf(entry) {
  const out = [{ label: 'sample', props: entry.sample }];
  for (const [prop, values] of Object.entries(entry.variants)) for (const v of values) out.push({ label: `${prop}: ${v}`, props: { ...entry.sample, [prop]: v } });
  for (const s of entry.states) out.push({ label: `state: ${s.name}`, props: { ...entry.sample, ...s.props } });
  return out;
}

/**
 * @param {import('../manifest.js').Entry} entry
 * @param {{ label: string, props: Record<string, unknown> }} v
 */
function tile(entry, v) {
  const t = document.createElement('div');
  t.className = 'z-gallery__tile';
  if (WIDE.has(entry.name)) t.dataset.wide = '';
  if (TALL.has(entry.name)) t.dataset.tall = '';
  const label = document.createElement('div');
  label.className = 'z-gallery__label';
  label.textContent = `${entry.name} ${v.label}`;
  t.append(label, entry.render(v.props));
  for (const d of t.querySelectorAll('dialog')) d.setAttribute('open', '');
  return t;
}

/** @param {string} theme */
function themeSection(theme) {
  const section = document.createElement('section');
  section.className = 'z-gallery__theme';
  section.dataset.theme = theme;
  const h = document.createElement('h2');
  h.textContent = theme;
  const grid = document.createElement('div');
  grid.className = 'z-gallery__grid';
  for (const entry of MANIFEST) for (const v of variantsOf(entry)) grid.appendChild(tile(entry, v));
  section.append(h, grid);
  return section;
}

async function main() {
  [...BASE_SHEETS, 'gallery/gallery.css', ...MANIFEST.map((e) => `components/${e.name}/${e.name}.css`)].forEach(loadSheet);
  const root = document.createElement('main');
  root.className = 'z-gallery';
  const motion = ui.Segmented({ items: ['full', 'reduced', 'off'].map((m) => ({ value: m, label: `motion: ${m}` })), value: 'full', onChange: (m) => { document.documentElement.dataset.motion = m; } });
  const density = ui.Segmented({ items: ['compact', 'regular', 'roomy'].map((d) => ({ value: d, label: d })), value: 'regular', onChange: (d) => { document.documentElement.dataset.density = d; } });
  const bar = document.createElement('div');
  bar.className = 'z-gallery__bar';
  bar.append(motion.el, density.el);
  root.append(bar, ...(await readManifestThemes()).map(themeSection));
  document.body.replaceChildren(root);
}

main();
