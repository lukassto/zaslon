import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { installDom, fakeClock, fire, press } from './helpers/dom.mjs';
import { ui } from '../index.js';
import { MANIFEST, entry } from '../manifest.js';
import { hasState } from '../lib/dom.js';
import * as buttonMod from '../components/button/index.js';
import * as chipMod from '../components/chip/index.js';
import * as tileMod from '../components/tile/index.js';
import * as ringMod from '../components/ring/index.js';
import * as dialogMod from '../components/dialog/index.js';
import * as toastMod from '../components/toast/index.js';
import * as breakdownMod from '../components/breakdown/index.js';
import * as skeletonMod from '../components/skeleton/index.js';
import * as iconMod from '../components/icon/index.js';

/** @type {ReturnType<typeof installDom>} */
let dom;
/** @type {ReturnType<typeof fakeClock>} */
let clock;
beforeEach(() => { dom = installDom(); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

/** @param {string} name @param {Record<string, unknown>} [over] */
const sample = (name, over = {}) => ({ ...entry(name).sample, ...over });

test('Nav: current link, indicator, badge', () => {
  const items = entry('nav').sample.items;
  const nav = ui.Nav({ items: /** @type {any} */ (items), current: 'overview' });
  const links = /** @type {HTMLElement[]} */ ([...nav.el.querySelectorAll('.z-nav__link')]);
  assert.equal(links[0].getAttribute('aria-current'), 'page');
  nav.setCurrent('rules');
  assert.equal(links[0].hasAttribute('aria-current'), false);
  assert.equal(links[2].getAttribute('aria-current'), 'page');
  assert.ok(hasState(/** @type {HTMLElement} */ (nav.el.querySelector('.z-nav__indicator')), 'ready'));
  nav.setBadge(4);
  assert.equal(nav.el.querySelector('.z-badge')?.textContent, '4');
  nav.setBadge(0);
  assert.equal(/** @type {HTMLElement} */ (nav.el.querySelector('.z-badge')).hidden, true);
  nav.layout();
});

test('Shell: titles, console dock, menu opens and closes on navigation', () => {
  const nav = ui.Nav({ items: /** @type {any} */ (entry('nav').sample.items), current: 'overview' });
  const sidebar = ui.Sidebar({ ...sample('sidebar'), nav: nav.el, onSearch: () => {} });
  const shell = ui.Shell({ sidebar, title: 'A', hint: 'b' });
  document.body.appendChild(shell.el);
  shell.setTitle('Activity', 'Audit');
  assert.equal(shell.el.querySelector('h1')?.textContent, 'Activity');
  shell.setConsole(true, 'drawer');
  assert.equal(shell.el.dataset.console, 'open');
  assert.equal(shell.el.dataset.dock, 'drawer');
  assert.ok(shell.el.querySelector('.z-shell__top .z-iconbutton') === null, 'a narrow screen has a bar of tabs, no menu button');
  assert.ok(shell.el.querySelector('.z-shell__body .z-shell__view'));
});

test('Sidebar: brand, search hands over, status', () => {
  let n = 0;
  const sb = ui.Sidebar({ ...sample('sidebar'), nav: document.createElement('nav'), onSearch: () => { n += 1; } });
  /** @type {HTMLElement} */ (sb.querySelector('.z-sidebar__search')).click();
  assert.equal(n, 1);
  assert.equal(sb.querySelector('.z-logo__name')?.textContent, 'Zaslon');
  assert.ok(sb.querySelector('.z-livedot'));
});

test('Logo: drawn mark or sanitised image, name', () => {
  assert.ok(ui.Logo().querySelector('.z-logo__mark'));
  assert.equal(ui.Logo({ src: 'data:image/svg+xml;utf8,x' }).querySelector('img')?.getAttribute('alt'), '');
  assert.equal(ui.LogoName('Harbor Guard').textContent, 'Harbor Guard');
});

test('Icon: every name draws, an unknown name draws nothing', () => {
  for (const name of iconMod.NAMES) assert.ok(ui.Icon({ name: /** @type {any} */ (name) }).childElementCount > 0, name);
  assert.equal(ui.Icon({ name: /** @type {any} */ ('nope') }).childElementCount, 0);
});

test('Feed, Feedrow', () => {
  const flushed = [];
  const f = ui.Feed({ variant: 'audit', onFlush: () => flushed.push(1) });
  f.dayhead('Today');
  const row = ui.Feedrow({ ...sample('feedrow'), tainted: true });
  const item = f.prepend(row, { fresh: true });
  assert.ok(hasState(item, 'new'));
  assert.ok(f.list.classList.contains('z-feed__audit'));
  f.setPending(2);
  const pill = /** @type {HTMLElement} */ (f.el.querySelector('.z-feed__new'));
  assert.equal(pill.hidden, false);
  assert.equal(pill.textContent, '2 new');
  pill.click();
  assert.equal(flushed.length, 1);
  f.setPending(0);
  assert.equal(pill.hidden, true);
  f.setPaused(true);
  assert.ok(hasState(f.el, 'paused'));
  assert.equal(f.el.querySelector('.z-feed__status')?.textContent, 'Paused');
  f.setPaused(false);
  let more = 0;
  f.more('Show more', () => { more += 1; }).click();
  assert.equal(more, 1);
  assert.ok(hasState(row, 'tainted'));
  let clicked = 0;
  ui.Feedrow({ ...sample('feedrow'), selected: true, onClick: () => { clicked += 1; } }).click();
  assert.equal(clicked, 1);
  assert.equal(row.querySelector('.z-feedrow__cmd')?.textContent, sample('feedrow').cmd);
});

test('Form rows, sections and the save bar', () => {
  const input = ui.Input({ label: 'n' });
  const row = ui.FormRow({ label: 'Idle', hint: 'minutes', control: input, narrow: true });
  assert.ok(input.classList.contains('z-formrow__number'));
  assert.equal(row.querySelector('b')?.textContent, 'Idle');
  assert.equal(ui.FormStatic('0.3.0').textContent, '0.3.0');
  assert.equal(ui.Form([ui.FormSection({ title: 'General', rows: [row] })]).querySelector('h3')?.textContent, 'General');
  const calls = [];
  const bar = ui.Savebar({ onSave: () => calls.push('save'), onDiscard: () => calls.push('discard') });
  bar.setCount(2);
  assert.ok(hasState(bar.el, 'on'));
  assert.equal(bar.el.getAttribute('aria-hidden'), 'false');
  const [discard, save] = /** @type {HTMLElement[]} */ ([...bar.el.querySelectorAll('button')]);
  discard.click();
  save.click();
  assert.deepEqual(calls, ['discard', 'save']);
  assert.ok(save.hasAttribute('data-write'));
  bar.setCount(0);
  assert.equal(hasState(bar.el, 'on'), false);
});

test('Codeblock renders command text only and highlights the span', () => {
  const block = ui.Codeblock({ text: 'git push --force', span: { start: 4, end: 8 } });
  assert.equal(block.querySelector('.z-codeblock__span')?.textContent, 'push');
  assert.equal(block.textContent, 'git push --force');
  assert.equal(ui.Codeblock({ text: 'ls', span: { start: 5, end: 9 } }).querySelector('mark'), null, 'an out of range span is ignored');
  assert.equal(ui.Codeblock({ text: 'ls', variant: 'card' }).tagName, 'PRE');
  const fields = ui.Codeblock({ variant: 'fields', fields: [['rule', 'x', 'str']] });
  assert.equal(fields.querySelector('.z-codeblock__key')?.textContent?.length, 14);
  assert.equal(ui.Codeblock({ variant: 'trace', lines: [['hit', 'hit']] }).querySelector('.z-codeblock__hit')?.textContent, 'hit');
});

test('Rail marks the current item and resolved states', () => {
  const rail = ui.Rail();
  rail.update([{ id: 'a', title: 'A', state: 'approve' }, { id: 'b', title: 'B' }], 'b');
  const items = /** @type {HTMLElement[]} */ ([...rail.el.querySelectorAll('.z-rail__item')]);
  assert.ok(hasState(items[0], 'approve'));
  assert.ok(hasState(items[1], 'current'));
  assert.equal(items[0].getAttribute('title'), 'A (approve)');
  rail.update([{ id: 'a', title: 'A' }], null);
  assert.equal(rail.el.querySelectorAll('.z-rail__item').length, 1);
});

test('Resolved: line with undo, drop collapses, no collapse delay without motion', () => {
  const r = ui.Resolved();
  let undone = 0;
  const line = r.add({ kind: 'dismiss', title: 'x'.repeat(100), onUndo: () => { undone += 1; } });
  assert.equal(r.el.querySelectorAll('.z-resolved__line').length, 1);
  assert.ok(r.el.querySelector('.z-resolved__sub'));
  assert.equal(r.el.querySelector('.z-resolved__text')?.textContent?.length, 'Dismissed: '.length + 70);
  /** @type {HTMLElement} */ (r.el.querySelector('.z-link')).click();
  assert.equal(undone, 1);
  line.drop();
  clock.tick(400);
  assert.equal(r.el.querySelectorAll('.z-resolved__line').length, 0);
  const later = r.add({ kind: 'later', title: 'y', onUndo: () => {} });
  assert.ok(r.el.querySelector('.z-resolved__sub') === null, 'later is not sent');
  document.documentElement.dataset.motion = 'off';
  later.drop();
  clock.tick(0);
  assert.equal(r.el.querySelectorAll('.z-resolved__line').length, 0);
});

test('every manifest entry has a sample the renderer accepts', () => {
  for (const e of MANIFEST) assert.ok(e.render(e.sample), e.name);
});

/** @param {number} left @param {number} width @returns {any} */
const box = (left, width) => ({ offsetLeft: left, offsetWidth: width });

test('Nav strip: the start moves to the beginning of a link, so no label is cut at the edge, and the active one stays in view', async () => {
  const { stripStart } = await import('../components/nav/nav.js');
  // Six links of 100 px in a 250 px strip.
  const links = [0, 100, 200, 300, 400, 500].map((l) => box(l, 100));
  for (const [i, link] of links.entries()) {
    const start = stripStart(links, link, 250);
    assert.ok(links.some((l) => l.offsetLeft === start), `link ${i}: starts on a link, not between two`);
    assert.ok(start <= link.offsetLeft && start + 250 >= link.offsetLeft + 100, `link ${i}: fully in view`);
  }
  assert.equal(stripStart(links, links[3], 250), 200, 'centred as far as it goes');
  assert.equal(stripStart(links, links[0], 250), 0);
});

test('Nav strip: it marks content hidden before its start as well as after its end', async () => {
  const { scrollHint } = await import('../lib/scrollhint.js');
  const el = document.createElement('div');
  Object.defineProperty(el, 'scrollWidth', { value: 600 });
  Object.defineProperty(el, 'clientWidth', { value: 300 });
  const repaint = scrollHint(el);
  assert.deepEqual([hasState(el, 'more'), hasState(el, 'before')], [true, false]);
  el.scrollLeft = 150;
  repaint();
  assert.deepEqual([hasState(el, 'more'), hasState(el, 'before')], [true, true]);
  el.scrollLeft = 300;
  repaint();
  assert.deepEqual([hasState(el, 'more'), hasState(el, 'before')], [false, true]);
});

test('Sidebar brand mark takes the theme text colour, not the accent', () => {
  const css = readFileSync(new URL('../components/logo/logo.css', import.meta.url), 'utf8');
  assert.match(css, /\.z-sidebar__brand \.z-logo \{[^}]*color: var\(--c-text\)/);
});
