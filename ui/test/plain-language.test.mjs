import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { adminContext, settle } from './helpers/admin.mjs';
import { fakeClock, installDom } from './helpers/dom.mjs';
import { render as query } from '../pages/query.js';
import { render as rules } from '../pages/rules.js';
import { chartPlanFor } from '../pages/query-result.js';

/** @type {ReturnType<typeof installDom>} */
let dom;
/** @type {ReturnType<typeof fakeClock>} */
let clock;
beforeEach(() => { dom = installDom({ motion: 'off' }); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

const all = (/** @type {ParentNode} */ root, /** @type {string} */ sel) => [...root.querySelectorAll(sel)].map((e) => /** @type {HTMLElement} */ (e));
const button = (/** @type {ParentNode} */ root, /** @type {string} */ label) => /** @type {HTMLButtonElement} */ (all(root, 'button').find((b) => b.textContent?.trim().startsWith(label)));
async function open(/** @type {(ctx: any) => { el: HTMLElement, destroy?: () => void }} */ mount, /** @type {any} */ ctx) {
  const page = mount(ctx);
  document.body.appendChild(page.el);
  await settle();
  await settle();
  return page;
}

test('chart: only a text and a number column with several rows earn a chart', () => {
  const rows = [['a', 3], ['b', 1]];
  assert.equal(chartPlanFor({ columns: ['rule', 'asks'], rows })?.kind, 'bars');
  assert.equal(chartPlanFor({ columns: ['rule', 'asks'], rows: [['a', 3]] }), null, 'one row');
  assert.equal(chartPlanFor({ columns: ['rule', 'verdict', 'asks'], rows: [['a', 'ask', 3], ['b', 'ask', 1]] }), null, 'three columns');
  assert.equal(chartPlanFor({ columns: ['a', 'b'], rows: [[1, 2], [3, 4]] }), null, 'no text column');
});

test('query: intro, view notes, result heading, SQL names in monospace and a collapsed chart', async () => {
  const page = await open(query, adminContext());
  const text = page.el.textContent ?? '';
  assert.match(text, /Your own read-only SQL over a search index built from the audit log/);
  assert.match(text, /Every call the guard judged, one row each\./);
  assert.match(text, /Result: \d+ rows, 2 columns/);
  assert.deepEqual(all(page.el, '.z-datagrid__sort').map((b) => b.hasAttribute('data-mono')), [true, true]);
  const section = /** @type {HTMLElement} */ (page.el.querySelector('.z-section'));
  assert.ok(section, 'the chart section is there');
  assert.equal(section.querySelector('.z-section__head')?.getAttribute('aria-expanded'), 'false', 'and collapsed');
  assert.match(section.textContent ?? '', /Chart: asks per rule/);
  page.destroy?.();
});

test('query: ticks choose the rows that export and draft act on, and the buttons say so', async () => {
  const ctx = adminContext();
  const page = await open(query, ctx);
  const n = all(page.el, '.z-datagrid tbody tr').length;
  assert.ok(button(page.el, `Export CSV: all ${n} rows`), 'no tick: all rows');
  assert.ok(button(page.el, `Draft a rule from all ${n} rows`));
  const box = /** @type {HTMLInputElement} */ (page.el.querySelector('tbody input[type="checkbox"]'));
  box.checked = true;
  box.dispatchEvent(new window.Event('change', { bubbles: true }));
  assert.ok(button(page.el, 'Export CSV: 1 selected row'));
  button(page.el, 'Export CSV: 1 selected row').click();
  assert.equal(ctx.downloads.at(-1).text.trim().split('\n').length, 2, 'header and the one ticked row');
  assert.match(page.el.textContent ?? '', /Tick rows to export or draft a rule from just those/);
  page.destroy?.();
});

test('rules: the detail reads in plain sections and keeps the YAML in a collapsed section', async () => {
  const page = await open(rules, adminContext());
  const text = page.el.textContent ?? '';
  for (const s of ['What the rule does', 'What happens', 'When it applies', 'Where it comes from', 'Zaslon asks you first.', 'Built in: it ships with Zaslon.', 'Customize: copy as your own rule', 'Technical details']) assert.ok(text.includes(s), s);
  assert.ok(text.includes('applies$ git push --force origin main'), 'a command the rule really matches');
  assert.ok(text.includes('does not apply$ git push origin feat/ledger'), 'a near miss that says what the rule leaves alone');
  const yaml = /** @type {HTMLElement} */ (all(page.el, '.z-codeblock').find((c) => c.textContent?.includes('scope: embedded')));
  const section = yaml.closest('.z-section');
  assert.ok(section, 'the YAML sits in a section');
  assert.equal(section.querySelector('.z-section__head')?.getAttribute('aria-expanded'), 'false');
  assert.match(text, /Type a command and Zaslon tells you whether it would run/);
  page.destroy?.();
});
