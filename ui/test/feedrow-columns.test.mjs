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
    assert.equal(own.length, 4, `${lang}: one rule for the card rows, the section rows, the audit rows and the narrow audit rows`);
    for (const g of own) {
      const m = /^var\(--sz-58\) calc\(var\(--sz-64\) \+ var\(--sz-(\d+)\)\) minmax\(0, calc\(var\(--sz-\d+\) - var\(--sz-(\d+)\)\)\)/.exec(g.value);
      assert.ok(m, `${lang}: chip and rule columns are written as calc`);
      assert.equal(m[1], m[2], `${lang}: the rule column gives back what the chip column adds`);
    }
  }
});

/** @param {string} value @returns {string[]} The top-level tracks of a `grid-template-columns` value. */
function tracks(value) {
  const out = [];
  let depth = 0;
  let cur = '';
  for (const ch of value) {
    if (ch === '(') depth += 1;
    if (ch === ')') depth -= 1;
    if (ch === ' ' && depth === 0) { out.push(cur); cur = ''; } else cur += ch;
  }
  return [...out, cur];
}

/** The width of the audit list at a 1280 px window: the 232 px sidebar, the 32 px page padding on both sides and the scrollbar gutter are taken off; the list is not in a card and has no column beside it. */
const LIST_1280 = 969;
const MIN_COMMAND = 220;
/** The same list at a 1024 px window, where the narrow rules apply: the container is the view without the sidebar and its scrollbar, less the page padding. */
const LIST_1024 = 713;
const GAP = 10;
const PADDING = 24;

test('the command column of an audit row keeps at least 220 px at 1280, and at 1024 where the row drops a column, in every language', () => {
  const audit = grids.filter((g) => g.selector.includes('.z-feed__audit') && !g.value.includes('auto'));
  assert.equal(audit.length, 2 * LOCALES.length, 'a wide and a narrow rule for English and for each other language');
  for (const g of audit) {
    const cols = tracks(g.value);
    const narrow = cols.length === 5;
    assert.equal(cols.filter((c) => c === 'minmax(0, 1fr)').length, 1, 'exactly one track takes the rest');
    const fixed = cols.filter((c) => c !== 'minmax(0, 1fr)').map((c) => {
      const cap = c.replace(/^minmax\(0, (.*)\)$/, '$1');
      return Function(`return ${cap.replace(/var\(--sz-(\d+)\)/g, '$1').replace(/calc/g, '')}`)();
    });
    const command = (narrow ? LIST_1024 : LIST_1280) - fixed.reduce((a, b) => a + b, 0) - GAP * (cols.length - 1) - PADDING;
    assert.ok(command >= MIN_COMMAND, `${g.selector.trim()}: ${command} px for the command`);
  }
});
