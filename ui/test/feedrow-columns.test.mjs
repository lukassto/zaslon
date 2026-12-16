import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import postcss from 'postcss';
import { LOCALES } from '../lib/i18n.js';

const css = postcss.parse(readFileSync(new URL('../components/feedrow/feedrow.css', import.meta.url), 'utf8'));
/** @type {{ selector: string, value: string }[]} */
const grids = [];
css.walkDecls('grid-template-columns', (d) => { grids.push({ selector: /** @type {postcss.Rule} */ (d.parent).selector, value: d.value }); });

test('the chip column of a feed row is a fixed width, never sized per row, so the commands start at one x', () => {
  const wide = grids.filter((g) => !/^var\(--sz-56\) auto/.test(g.value) && !g.selector.includes('--sz') && g.value.split(' ').length > 4);
  for (const g of wide.filter((x) => x.selector !== '.z-feedrow')) assert.ok(!/\bauto\b/.test(g.value), `${g.selector}: no auto track`);
});

test('every language other than English has its own chip column, and the rule column gives that width back', () => {
  for (const lang of LOCALES.filter((l) => l !== 'en')) {
    const own = grids.filter((g) => g.selector.includes(`:lang(${lang})`));
    assert.equal(own.length, 3, `${lang}: one rule for the card rows, the section rows and the audit rows`);
    for (const g of own) {
      const m = /^var\(--sz-58\) calc\(var\(--sz-64\) \+ var\(--sz-(\d+)\)\) minmax\(0, calc\(var\(--sz-\d+\) - var\(--sz-(\d+)\)\)\)/.exec(g.value);
      assert.ok(m, `${lang}: chip and rule columns are written as calc`);
      assert.equal(m[1], m[2], `${lang}: the rule column gives back what the chip column adds`);
    }
  }
});
