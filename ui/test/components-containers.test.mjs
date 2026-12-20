import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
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

test('Empty and Allclear', () => {
  assert.equal(ui.Empty({ text: 'None' }).textContent, 'None');
  const a = ui.Allclear({ title: 'All clear', text: 'Nothing waits.' });
  a.setSub('One in flight');
  assert.equal(a.el.querySelector('.z-allclear__sub')?.textContent, 'One in flight');
  assert.ok(a.el.querySelector('.z-icon'));
});

test('Stats, Card, Table, Tile, Sharebar', () => {
  assert.equal(ui.Stats({ items: [ui.Tag('a'), ui.Tag('b')], by: ui.Tag('c') }).querySelectorAll('span').length >= 3, true);
  const card = ui.Card({ title: 'T', body: 'B', actions: ui.Tag('x') });
  assert.equal(card.querySelector('h2')?.textContent, 'T');
  const table = ui.Table({ columns: ['A', 'B'], rows: [{ cells: ['1', '2'], loosened: true }, { cells: ['3', '4'] }] });
  assert.equal(table.querySelectorAll('th').length, 2);
  assert.equal(table.querySelector('td')?.getAttribute('data-label'), 'A');
  assert.ok(hasState(/** @type {HTMLElement} */ (table.querySelector('tbody tr')), 'loosened'));
  for (const tone of Object.keys(tileMod.TONES)) assert.equal(ui.Tile({ label: 'L', value: '1', tone: /** @type {any} */ (tone) }).dataset.tone, tone);
  const t = ui.Tile({ label: 'L', value: '1', sub: 's', spark: [1, 3, 2], ring: ui.Tag('r') });
  assert.ok(t.querySelector('.z-tile__spark polyline') && t.querySelector('.z-tile__ring'));
  assert.equal(tileMod.sparkPoints([5]).split(' ').length, 1);
  assert.equal(tileMod.sparkPoints([0, 10]).split(' ').length, 2);
  const bar = ui.Sharebar({ segments: [{ by: 'rule', label: 'rule', count: 3 }, { by: 'typed', label: 'typed', count: 1 }] });
  assert.equal(bar.querySelectorAll('.z-sharebar__segment').length, 2);
  assert.equal(/** @type {HTMLElement} */ (bar.querySelector('.z-sharebar__segment')).style.getPropertyValue('--_grow'), '3');
});

test('Section folds and unfolds and reports', () => {
  const seen = [];
  const sec = ui.Section({ title: 'T', body: ui.Tag('x'), onToggle: (o) => seen.push(o) });
  const head = /** @type {HTMLElement} */ (sec.el.querySelector('.z-section__head'));
  assert.equal(sec.isOpen(), false);
  head.click();
  assert.equal(sec.isOpen(), true);
  assert.equal(head.getAttribute('aria-expanded'), 'true');
  head.click();
  assert.deepEqual(seen, [true, false]);
  sec.set(true);
  assert.equal(sec.isOpen(), true);
});

test('Breakdown: split into top and Other, shares, selection, expand', () => {
  const rows = [3, 5, 1, 9, 2, 7].map((count, i) => ({ key: `k${i}`, label: `row ${i}`, count }));
  const { top, rest, total } = breakdownMod.splitRows(rows, 3);
  assert.deepEqual(top.map((r) => r.count), [9, 7, 5]);
  assert.equal(rest.length, 3);
  assert.equal(total, 27);
  assert.equal(breakdownMod.splitRows(rows, 5).rest.length, 0, 'one leftover row is shown, not folded');
  assert.equal(breakdownMod.splitRows([{ count: 0 }], 3).total, 1, 'an empty set never divides by zero');
  const picked = [];
  const bd = ui.Breakdown({ title: 'By', rows, topN: 3, unit: 'decisions', onSelect: (k) => picked.push(k) });
  assert.equal(bd.querySelectorAll('.z-breakdown__bar i').length, 4);
  assert.equal(bd.querySelector('.z-breakdown__total')?.textContent, '27 decisions');
  /** @type {HTMLElement} */ (bd.querySelector('.z-breakdown__row')).click();
  assert.deepEqual(picked, ['k3']);
  const other = /** @type {HTMLElement} */ (bd.querySelector('.z-breakdown__other'));
  other.click();
  assert.equal(other.getAttribute('aria-expanded'), 'true');
  assert.ok(hasState(/** @type {HTMLElement} */ (bd.querySelector('.z-breakdown__rest')), 'open'));
  other.click();
  assert.equal(other.getAttribute('aria-expanded'), 'false');
});

test('Ring: countdown text, low tone, one pulse, expiry callback, destroy stops the timer', () => {
  const now = clock.now();
  let expired = 0;
  const r = ui.Ring({ createdAt: now - 1000, expiresAt: now + ringMod.LOW_MS + 2000, onExpired: () => { expired += 1; } });
  assert.equal(hasState(r.el, 'low'), false);
  clock.tick(3000);
  assert.ok(hasState(r.el, 'low'));
  clock.tick(ringMod.LOW_MS - ringMod.PULSE_MS);
  assert.ok(hasState(r.el, 'pulse'));
  clock.tick(500);
  assert.equal(hasState(r.el, 'pulse'), false);
  clock.tick(ringMod.PULSE_MS);
  assert.equal(expired, 1);
  assert.equal(r.el.querySelector('.z-ring__text')?.textContent, 'expired');
  clock.tick(5000);
  assert.equal(expired, 1, 'expiry fires once');
  const again = ui.Ring({ createdAt: now, expiresAt: now + 5000 });
  again.destroy();
  assert.equal(clock.pending(), 0);
});

test('Toasts: lifetime, undo, hover pause, dismiss, reduced motion removes at once', () => {
  const t = ui.Toasts();
  document.body.appendChild(t.el);
  t.show('Saved', { kind: 'ok' });
  assert.equal(t.el.querySelectorAll('.z-toast').length, 1);
  clock.tick(toastMod.LIFE.plain);
  clock.tick(200);
  assert.equal(t.el.querySelectorAll('.z-toast').length, 0);
  let undone = 0;
  t.show('Approved', { undo: () => { undone += 1; } });
  const toast = /** @type {HTMLElement} */ (t.el.querySelector('.z-toast'));
  assert.ok(toast.querySelector('.z-toast__bar'));
  fire(toast, 'mouseenter');
  assert.ok(hasState(toast, 'paused'));
  clock.tick(toastMod.LIFE.undo * 2);
  assert.equal(t.el.querySelectorAll('.z-toast').length, 1, 'hover keeps it');
  fire(toast, 'mouseleave');
  clock.tick(toastMod.LIFE.undo + 200);
  assert.equal(t.el.querySelectorAll('.z-toast').length, 0, 'the full time is left after hovering');
  t.show('Late', { undo: () => {} });
  const late = /** @type {HTMLElement} */ (t.el.querySelector('.z-toast'));
  clock.tick(toastMod.LIFE.undo - 500);
  fire(late, 'mouseenter');
  fire(late, 'mouseleave');
  clock.tick(toastMod.LIFE.rest + 200);
  assert.equal(t.el.querySelectorAll('.z-toast').length, 0, 'at least the rest time is left');
  t.show('Again', { undo: () => { undone += 1; } });
  /** @type {HTMLElement} */ (t.el.querySelector('.z-toast__undo')).click();
  assert.equal(undone, 1);
  clock.tick(200);
  assert.equal(t.el.querySelectorAll('.z-toast').length, 0);
  document.documentElement.dataset.motion = 'off';
  t.show('Quick');
  /** @type {HTMLElement} */ (t.el.querySelector('.z-toast__close')).click();
  clock.tick(0);
  assert.equal(t.el.querySelectorAll('.z-toast').length, 0, 'no fade without motion');
  for (const kind of Object.keys(toastMod.KINDS)) t.show('k', { kind: /** @type {any} */ (kind) });
  assert.equal(t.el.querySelectorAll('.z-toast').length, 3);
});

test('Dialog: confirm is locked, cancel and Escape resolve false, validation blocks', async () => {
  const d = ui.Dialog({ title: 'Approve', lines: ['a', 'b'], loosens: 'x', never: 'y', cap: 'z', cta: 'Do it', validate: () => (valid ? null : 'Enter the code.') });
  let valid = false;
  const result = d.show();
  assert.equal(d.confirm.disabled, true);
  assert.ok(hasState(d.confirm, 'locking'));
  assert.ok(d.confirm.querySelector('.z-button__fill'), 'the lock fills the confirm button');
  clock.tick(dialogMod.LOCK_MS - 1);
  assert.equal(d.confirm.disabled, true);
  clock.tick(1);
  assert.equal(d.confirm.disabled, false);
  d.confirm.click();
  assert.equal(d.el.querySelector('.z-dialog__error')?.textContent, 'Enter the code.');
  valid = true;
  d.confirm.click();
  assert.equal(await result, true);
  assert.equal(d.el.isConnected, false);

  const second = ui.Dialog({ title: 'Again' });
  const r2 = second.show();
  second.cancel.click();
  assert.equal(await second.show === undefined, false);
  assert.equal(await r2, false);

  const third = ui.Dialog({ title: 'Esc', lockMs: 10 });
  const r3 = third.show();
  const cancel = new window.Event('cancel', { cancelable: true });
  third.el.dispatchEvent(cancel);
  assert.equal(cancel.defaultPrevented, true);
  assert.equal(await r3, false);
  const fourth = ui.Dialog({ title: 'Leave', lockMs: 10 });
  const r4 = fourth.show();
  window.dispatchEvent(new window.Event('hashchange'));
  assert.equal(await r4, false, 'moving to another page cancels the dialog');
  assert.equal(fourth.el.isConnected, false);
  assert.equal(clock.pending(), 0, 'no timer survives the dialog');
});

test('Drawer: open, close, Escape, focus returns to the opener', () => {
  let closed = 0;
  const trigger = ui.Button({ label: 'Open' });
  document.body.appendChild(trigger);
  trigger.focus();
  const d = ui.Drawer({ title: 'Explain', linkLabel: 'Open in Console', onClose: () => { closed += 1; } });
  document.body.appendChild(d.el);
  assert.equal(d.isOpen(), false);
  d.open();
  assert.equal(d.isOpen(), true);
  assert.equal(d.el.getAttribute('aria-hidden'), 'false');
  press(d.el, 'Escape');
  assert.equal(d.isOpen(), false);
  assert.equal(document.activeElement, trigger);
  assert.equal(closed, 1);
  d.close();
  assert.equal(closed, 1, 'closing twice reports once');
  d.open();
  /** @type {HTMLElement} */ (d.el.querySelector('.z-iconbutton')).click();
  assert.equal(d.isOpen(), false);
});

test('Palette: items from the server join after a pause, only for the same words, and a failure changes nothing', async () => {
  const asked = [];
  let fail = false;
  const server = [{ group: 'Decisions', label: 'git push --force', run: () => {} }];
  const p = ui.Palette({
    search: () => [{ group: 'Pages', label: 'Go to Activity', run: () => {} }],
    searchMore: async (q) => { asked.push(q); if (fail) throw new Error('down'); return server; },
  });
  document.body.appendChild(p.el);
  p.open('');
  const input = /** @type {HTMLInputElement} */ (p.el.querySelector('input'));
  input.value = 'f';
  fire(input, 'input');
  clock.tick(500);
  assert.deepEqual(asked, [], 'one character is too little to ask the server');
  input.value = 'force';
  fire(input, 'input');
  clock.tick(100);
  assert.deepEqual(asked, [], 'it waits for a pause in typing');
  clock.tick(60);
  await Promise.resolve();
  await Promise.resolve();
  assert.deepEqual(asked, ['force']);
  assert.deepEqual([...p.el.querySelectorAll('.z-palette__group')].map((g) => g.textContent), ['Pages', 'Decisions']);
  input.value = 'forced';
  fire(input, 'input');
  assert.equal(p.el.querySelectorAll('.z-palette__group').length, 1, 'new words clear the old server items at once');
  fail = true;
  clock.tick(200);
  await Promise.resolve();
  await Promise.resolve();
  assert.equal(p.el.querySelectorAll('.z-palette__group').length, 1, 'an error leaves the quick items as they are');
});

test('Palette: filter, arrows, Enter runs, backdrop click closes', () => {
  const ran = [];
  const items = [{ group: 'Pages', label: 'Go to Activity', hint: 'g a', run: () => ran.push('activity') }, { group: 'Pages', label: 'Go to Rules', run: () => ran.push('rules') }, { group: 'Actions', label: 'Try', run: () => ran.push('try') }];
  const searches = [];
  const p = ui.Palette({ search: (q) => { searches.push(q); return q ? items.filter((i) => i.label.toLowerCase().includes(q)) : items; } });
  document.body.appendChild(p.el);
  p.open('');
  assert.equal(p.el.querySelectorAll('.z-palette__item').length, 3);
  assert.equal(p.el.querySelectorAll('.z-palette__group').length, 2);
  const input = /** @type {HTMLInputElement} */ (p.el.querySelector('input'));
  press(input, 'ArrowDown');
  assert.ok(hasState(/** @type {HTMLElement} */ (p.el.querySelectorAll('.z-palette__item')[1]), 'sel'));
  press(input, 'ArrowDown');
  press(input, 'ArrowDown');
  press(input, 'ArrowUp');
  assert.ok(hasState(/** @type {HTMLElement} */ (p.el.querySelectorAll('.z-palette__item')[1]), 'sel'));
  input.value = 'try';
  fire(input, 'input');
  assert.equal(p.el.querySelectorAll('.z-palette__item').length, 1);
  input.value = 'zzz';
  fire(input, 'input');
  assert.equal(p.el.querySelector('.z-palette__group')?.textContent, 'No results');
  input.value = '';
  fire(input, 'input');
  press(input, 'Enter');
  assert.equal(p.el.open, false);
  p.open('x');
  p.el.click();
  assert.equal(p.el.open, false);
  assert.ok(searches.length > 3);
});

test('Console: open, close, dock, commands, log, sections, Escape', () => {
  const states = [];
  const commands = [];
  const c = ui.Console({ onCommand: (t) => commands.push(t), onState: (s) => states.push(s), placeholder: 'explain' });
  c.open();
  assert.equal(c.isOpen(), true);
  assert.equal(c.el.getAttribute('aria-hidden'), 'false');
  c.setDock('drawer');
  assert.equal(c.dock(), 'drawer');
  assert.equal(c.el.querySelector('.z-link')?.textContent, 'dock: drawer');
  /** @type {HTMLElement} */ (c.el.querySelector('.z-link')).click();
  assert.equal(c.dock(), 'split');
  c.input.value = '  explain e-1  ';
  fire(c.el.querySelector('form'), 'submit');
  assert.deepEqual(commands, ['explain e-1']);
  assert.equal(c.input.value, '');
  fire(c.el.querySelector('form'), 'submit');
  assert.equal(commands.length, 1, 'an empty line is not a command');
  c.print('hello', 'warn');
  assert.equal(c.el.querySelector('.z-console__out')?.getAttribute('data-state'), 'warn');
  c.clearLog();
  assert.ok(c.el.querySelector('.z-console__out') === null);
  c.section('Fields', ui.Tag('x'));
  assert.equal(c.body.querySelectorAll('.z-console__section').length, 1);
  c.empty('No subject');
  assert.equal(c.body.querySelector('.z-console__empty')?.textContent, 'No subject');
  const lane = c.lane({ label: 's-1', ticks: [{ at: 25, verdict: 'ask', me: true }], axis: ['a', 'b'] });
  assert.equal(/** @type {HTMLElement} */ (lane.querySelector('.z-console__tick')).style.getPropertyValue('--_at'), '25%');
  c.setTitle('e-1');
  assert.equal(c.el.querySelector('.z-text')?.textContent, 'e-1');
  press(c.el, 'Escape');
  assert.equal(c.isOpen(), false);
  assert.equal(states.at(-1)?.open, false);
});

test('StatusBar: the write switch asks, the caller arms, the idle time and the keys show', () => {
  const asked = [];
  let consoled = 0;
  const bar = ui.StatusBar({ onWrite: (v) => asked.push(v), onConsole: () => { consoled += 1; } });
  const sw = /** @type {HTMLElement} */ (bar.el.querySelector('.z-statusbar__write'));
  sw.click();
  assert.deepEqual(asked, [true]);
  assert.equal(sw.getAttribute('aria-checked'), 'false', 'the switch waits for the confirmation');
  assert.equal(bar.el.querySelector('.z-statusbar__state')?.textContent, 'Read-only');
  assert.equal(bar.el.querySelector('.z-statusbar__hintword')?.textContent, 'Enable changes');
  bar.setArmed(true);
  assert.equal(sw.getAttribute('aria-checked'), 'true');
  assert.ok(hasState(bar.el, 'armed'));
  assert.equal(bar.el.querySelector('.z-statusbar__state')?.textContent, 'Changes enabled');
  bar.setIdle('stops in 29:00');
  assert.equal(bar.el.querySelector('.z-statusbar__hintword')?.textContent, 'stops in 29:00');
  sw.click();
  assert.deepEqual(asked, [true, false], 'a second click asks to turn them off');
  bar.setArmed(false);
  assert.equal(bar.el.querySelector('.z-statusbar__hintword')?.textContent, 'Enable changes');
  bar.nudge();
  assert.ok(hasState(sw, 'nudge'));
  bar.setHints([['a', 'approve'], ['d', 'dismiss']]);
  assert.equal(bar.el.querySelectorAll('.z-statusbar__hint').length, 2);
  bar.setHook('Hook p50 3.0 ms');
  bar.setLast(null);
  assert.equal(/** @type {HTMLElement} */ (bar.el.querySelectorAll('.z-statusbar__item')[2]).hidden, true, 'no event yet, nothing shown');
  bar.toggle.click();
  assert.equal(consoled, 1);
  bar.setConsoleOpen(true);
  assert.equal(bar.toggle.getAttribute('aria-pressed'), 'true');
});

test('Banner: shows while changes are on, names the time left and turns them off', () => {
  let off = 0;
  const banner = ui.Banner({ onTurnOff: () => { off += 1; } });
  assert.equal(banner.el.hidden, true);
  banner.show(true);
  banner.setLeft('(29:00)');
  assert.equal(banner.el.hidden, false);
  assert.match(banner.el.textContent ?? '', /Changes are enabled\./);
  assert.match(banner.el.textContent ?? '', /29:00/);
  /** @type {HTMLElement} */ (banner.el.querySelector('.z-button')).click();
  assert.equal(off, 1);
  banner.show(false);
  assert.equal(banner.el.hidden, true);
});

