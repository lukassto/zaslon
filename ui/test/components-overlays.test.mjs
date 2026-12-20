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

test('Nav: groups with a label, current link, pinned bottom, badges and the health dot', () => {
  const nav = ui.Nav(/** @type {any} */ (entry('nav').sample));
  assert.deepEqual([...nav.el.querySelectorAll('.z-nav__heading')].map((n) => n.textContent), ['Work', 'Policy']);
  assert.equal(nav.el.querySelectorAll('.z-nav__bottom .z-nav__link').length, 2, 'Health and Settings sit at the foot');
  const links = /** @type {HTMLElement[]} */ ([...nav.el.querySelectorAll('.z-nav__link')]);
  const on = () => links.filter((l) => l.getAttribute('aria-current') === 'page').map((l) => l.dataset.id);
  assert.deepEqual(on(), ['activity']);
  nav.setCurrent('rules');
  assert.deepEqual(on(), ['rules']);
  nav.setBadge(4);
  const badge = /** @type {HTMLElement} */ (nav.el.querySelector('[data-id="overview"] .z-badge'));
  assert.equal(badge.textContent, '4');
  nav.setBadge(0);
  assert.equal(badge.hidden, true);
  nav.setLearn(2);
  assert.equal(nav.el.querySelector('[data-id="learn"] .z-badge')?.textContent, '2');
  const dot = /** @type {HTMLElement} */ (nav.el.querySelector('[data-id="health"] .z-livedot'));
  assert.equal(dot.hidden, true, 'no verdict of the doctor yet');
  nav.setHealth('warn');
  assert.equal(dot.dataset.variant, 'warn');
  assert.equal(dot.hidden, false);
  nav.layout();
});

test('Shell: the page header, console dock and the place for the page', () => {
  const nav = ui.Nav(/** @type {any} */ (entry('nav').sample));
  const sidebar = ui.Sidebar({ ...sample('sidebar'), nav: nav.el, onSearch: () => {}, onHelp: () => {}, onTheme: () => {} });
  const statusbar = ui.StatusBar({ onWrite: () => {}, onConsole: () => {} });
  const shell = ui.Shell({ sidebar: sidebar.el, title: 'A', hint: 'b', statusbar: statusbar.el });
  document.body.appendChild(shell.el);
  shell.setTitle('Activity', 'Audit');
  assert.equal(shell.el.querySelector('h1')?.textContent, 'Activity');
  assert.equal(shell.el.querySelector('.z-pageheader__sub')?.textContent, 'Audit');
  shell.setHeader({ title: 'Rules', sub: 'Look up', primary: ui.Button({ label: 'New', variant: 'primary' }) });
  assert.equal(shell.el.querySelectorAll('.z-pageheader .z-button[data-variant="primary"]').length, 1);
  shell.place(ui.Tag('page'));
  assert.ok(shell.el.querySelector('.z-shell__content .z-tag'));
  shell.setConsole(true, 'drawer');
  assert.equal(shell.el.dataset.console, 'open');
  assert.equal(shell.el.dataset.dock, 'drawer');
  assert.ok(shell.el.querySelector('.z-shell__body .z-shell__view'));
  assert.ok(shell.el.querySelector(':scope > .z-statusbar'), 'the status bar closes the frame');
});

test('Sidebar: brand, search hands over, status dot, theme button', () => {
  let searched = 0;
  let themed = 0;
  const sb = ui.Sidebar({ ...sample('sidebar'), nav: document.createElement('nav'), onSearch: () => { searched += 1; }, onHelp: () => {}, onTheme: () => { themed += 1; } });
  assert.equal(sb.el.querySelector('input'), null, 'the search field is gone');
  /** @type {HTMLElement} */ (sb.el.querySelector('.z-sidebar__brand .z-iconbutton')).click();
  assert.equal(searched, 1);
  assert.equal(sb.el.querySelector('.z-logo__name')?.textContent, 'Zaslon');
  sb.setStatus('fail', '2 checks failing');
  assert.equal(sb.el.querySelector('.z-sidebar__status .z-livedot')?.getAttribute('data-variant'), 'fail');
  assert.equal(sb.el.querySelector('.z-sidebar__statustext')?.textContent, '2 checks failing');
  assert.equal(sb.el.querySelector('.z-sidebar__version')?.getAttribute('href'), '#/settings?tab=about');
  sb.setTheme(false);
  /** @type {HTMLElement} */ (sb.el.querySelector('.z-sidebar__theme .z-iconbutton')).click();
  assert.equal(themed, 1);
});

test('PageHeader: one title line, one sub line, one primary action and a menu', () => {
  const head = ui.PageHeader({ title: 'Approvals', sub: 'Releases and hosts', primary: ui.Button({ label: 'Add', variant: 'primary' }), secondary: [ui.Button({ label: 'Export', variant: 'ghost' })] });
  assert.equal(head.querySelector('h1')?.textContent, 'Approvals');
  assert.equal(head.querySelector('.z-pageheader__sub')?.textContent, 'Releases and hosts');
  assert.equal(head.querySelectorAll('.z-pageheader__actions .z-button').length, 2);
  assert.equal(ui.PageHeader({ title: 'T', sub: '' }).querySelector('.z-pageheader__actions')?.childElementCount, 0);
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

test('Codeblock diff marks every line with a character, so a change reads without colour', () => {
  const block = ui.Codeblock({ variant: 'diff', diff: [[' ', 'approvals:'], ['+', '  - kind: learned'], ['-', '  - kind: typed']] });
  assert.deepEqual([...block.querySelectorAll('.z-codeblock__mark')].map((m) => m.textContent), [' ', '+', '-']);
  assert.deepEqual([...block.querySelectorAll('.z-codeblock__line')].map((l) => l.getAttribute('data-state')), [null, 'add', 'del']);
  assert.equal(block.textContent, ' approvals:+  - kind: learned-  - kind: typed');
});

test('Menu ghost is a quiet text button for a header that has a primary', () => {
  const menu = ui.Menu({ label: 'Examples', variant: 'ghost', items: [{ id: 'a', label: 'A' }], onPick: () => {} });
  assert.equal(menu.el.querySelector('[data-menu]')?.getAttribute('data-variant'), 'ghost');
  assert.equal(menu.el.querySelector('[data-menu]')?.textContent?.trim(), 'Examples');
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
