import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync, existsSync } from 'node:fs';
import { MANIFEST } from '../manifest.js';
import { fakeClock, installDom } from './helpers/dom.mjs';
import { cases, elementsOf, INTERACTIVE } from './helpers/catalogue.mjs';
import { SLOTS, OTHER } from '../components/breakdown/index.js';

const ROOT = new URL('..', import.meta.url).pathname;
const BLOCKS = new Set(MANIFEST.flatMap((e) => [e.name, ...(e.blocks ?? [])]));
const PARTS = new Map(MANIFEST.flatMap((e) => [[e.name, new Set(e.parts)], ...(e.blocks ?? []).map((b) => [b, new Set()])]));
/** Values per data attribute that the manifest declares as variants. */
const VARIANT_VALUES = new Map();
for (const e of MANIFEST) for (const [prop, values] of Object.entries(e.variants)) VARIANT_VALUES.set(prop, new Set([...(VARIANT_VALUES.get(prop) ?? []), ...values]));
/** Data attributes that carry data or state, not a catalogue variant. */
const FREE = new Set(['id', 'value', 'label', 'by', 'state', 'num', 'mono', 'write', 'clickable', 'slot', 'console', 'dock', 'menu', 'popover', 'size', 'tone', 'kind', 'variant', 'verdict', 'outcome', 'type']);
const cssText = () => readdirSync(`${ROOT}components`).flatMap((d) => readdirSync(`${ROOT}components/${d}`).filter((f) => f.endsWith('.css')).map((f) => readFileSync(`${ROOT}components/${d}/${f}`, 'utf8'))).join('\n');
const STATES = new Set([...cssText().matchAll(/\[data-state~="([a-z-]+)"\]/g)].map((m) => m[1]));

/** @type {{ restore: () => void }} */
let dom;
/** @type {{ restore: () => void }} */
let clock;
before(() => { dom = installDom(); clock = fakeClock(); });
after(() => { clock.restore(); dom.restore(); });

test('every component has a folder, a factory module, an index and a stylesheet', () => {
  assert.equal(new Set(MANIFEST.map((e) => e.name)).size, MANIFEST.length, 'names are unique');
  for (const e of MANIFEST) {
    for (const file of [`${e.name}.js`, 'index.js', `${e.name}.css`]) assert.ok(existsSync(`${ROOT}components/${e.name}/${file}`), `${e.name}/${file}`);
  }
  const folders = readdirSync(`${ROOT}components`);
  assert.deepEqual(folders.filter((f) => !BLOCKS.has(f)), [], 'a folder without a manifest entry');
});

for (const c of cases()) {
  test(`renders ${c.label} inside the closed catalogue`, () => {
    const node = c.entry.render(c.props);
    assert.ok(node, 'renders a node');
    const els = elementsOf(node);
    assert.ok(els.length > 0, 'renders an element');
    for (const el of els) {
      const style = el.getAttribute('style');
      if (style !== null) assert.match(style, /^(?:--_[a-z0-9-]+:[^;]+;?\s*)+$/, `only component-local custom properties in style: ${style}`);
      for (const a of el.getAttributeNames()) assert.ok(!a.startsWith('on'), `no ${a} attribute`);
      for (const cls of el.classList) {
        const m = /^z-([a-z0-9]+)(?:__([a-z0-9]+))?$/.exec(cls);
        assert.ok(m, `class ${cls} is z-block or z-block__part`);
        assert.ok(BLOCKS.has(m[1]), `block ${m[1]} is in the manifest`);
        if (m[2]) assert.ok(PARTS.get(m[1])?.has(m[2]), `part ${cls} is declared`);
      }
      for (const a of el.getAttributeNames().filter((n) => n.startsWith('data-'))) {
        const name = a.slice(5);
        assert.ok(FREE.has(name) || VARIANT_VALUES.has(name), `data attribute ${a} is known`);
        const value = el.getAttribute(a) ?? '';
        if (name === 'state') for (const s of value.split(' ').filter(Boolean)) assert.ok(STATES.has(s), `state ${s} has CSS`);
        else if (name === 'slot') assert.ok([...SLOTS, OTHER].includes(value), `slot ${value}`);
        else if (VARIANT_VALUES.has(name) && !['id', 'by'].includes(name) && value !== '') assert.ok(VARIANT_VALUES.get(name)?.has(value), `${a}="${value}" is a declared variant value`);
      }
      if (el.matches(INTERACTIVE) && !el.closest('dialog')) {
        const ok = el.closest('[class*="z-"]');
        assert.ok(ok && [...el.classList, ...(el.closest('[class*="z-"]')?.classList ?? [])].some((k) => k.startsWith('z-')), `${el.tagName} is inside a catalogue block`);
      }
    }
  });
}

test('interactive elements always carry a catalogue class', () => {
  for (const c of cases()) {
    for (const el of elementsOf(c.entry.render(c.props))) {
      if (!el.matches(INTERACTIVE)) continue;
      const own = [...el.classList].some((k) => k.startsWith('z-'));
      const parent = el.parentElement ? el.closest('[class*="z-"]') : null;
      assert.ok(own || parent, `${c.label}: ${el.tagName} without catalogue ancestor`);
    }
  }
});

test('the DOM helper never parses markup strings', () => {
  const node = /** @type {HTMLElement} */ (MANIFEST.find((e) => e.name === 'codeblock')?.render({ text: '<img src=x onerror=alert(1)>' }));
  assert.equal(node.querySelector('img'), null);
  assert.equal(node.textContent, '<img src=x onerror=alert(1)>');
});
