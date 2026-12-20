import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock, fire, press } from './helpers/dom.mjs';
import { ui } from '../index.js';
import { MANIFEST, entry } from '../manifest.js';
import { hasState } from '../lib/dom.js';
import { setWriteGate } from '../lib/writegate.js';
import * as buttonMod from '../components/button/index.js';
import * as chipMod from '../components/chip/index.js';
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

test('Button: variants, sizes, write mark, disabled and click', () => {
  let clicks = 0;
  for (const variant of Object.keys(buttonMod.VARIANTS)) assert.equal(ui.Button({ label: 'x', variant: /** @type {any} */ (variant) }).dataset.variant, variant);
  for (const size of Object.keys(buttonMod.SIZES)) assert.equal(ui.Button({ label: 'x', size: /** @type {any} */ (size) }).dataset.size, size);
  const b = ui.Button({ label: 'Go', write: true, icon: 'search', kbd: 'g', onClick: () => { clicks += 1; } });
  assert.ok(b.hasAttribute('data-write'));
  assert.equal(b.querySelector('.z-icon') !== null && b.querySelector('.z-kbd') !== null, true);
  b.click();
  assert.equal(clicks, 1);
  const d = ui.Button({ label: 'No', disabled: true });
  assert.equal(d.disabled, true);
  assert.equal(d.type, 'button');
});

test('IconButton: accessible name and click', () => {
  let n = 0;
  const b = ui.IconButton({ label: 'Close drawer', onClick: () => { n += 1; } });
  assert.equal(b.getAttribute('aria-label'), 'Close drawer');
  b.click();
  assert.equal(n, 1);
});

test('Chip: verdict text, outcome and monitored state', () => {
  for (const verdict of Object.keys(chipMod.VERDICTS)) {
    const c = ui.Chip({ verdict: /** @type {any} */ (verdict) });
    assert.equal(c.textContent, verdict);
    assert.equal(c.dataset.verdict, verdict);
  }
  const c = ui.Chip({ verdict: 'ask', outcome: 'ran', monitored: true });
  assert.equal(c.dataset.outcome, 'ran');
  assert.ok(hasState(c, 'monitored'));
});

test('Signal, Badge, Kbd, Tag, Pill, Text, Link, LiveDot, Spacer', () => {
  assert.equal(ui.Badge(3).textContent, '3');
  assert.equal(ui.Badge(3).hidden, false);
  assert.equal(ui.Badge(0).hidden, true);
  assert.equal(ui.Kbd('g o').tagName, 'KBD');
  assert.equal(ui.Tag('network').textContent, 'network');
  assert.equal(ui.Pill({ variant: 'dry', text: 'dry run' }).tagName, 'SPAN');
  let n = 0;
  const grace = ui.Pill({ variant: 'grace', text: 'Confirmed', onClick: () => { n += 1; } });
  assert.equal(grace.tagName, 'BUTTON');
  grace.click();
  assert.equal(n, 1);
  const t = ui.Text({ text: 'x', tone: 'dim', as: 'code', mono: true, num: true });
  assert.equal(t.tagName, 'CODE');
  assert.ok(t.hasAttribute('data-mono') && t.hasAttribute('data-num'));
  const a = ui.Link({ label: 'Rules', href: '#/rules' });
  assert.equal(a.tagName, 'A');
  assert.equal(ui.Link({ label: 'Undo', variant: 'quiet' }).tagName, 'BUTTON');
  assert.equal(ui.LiveDot({ variant: 'off' }).dataset.variant, 'off');
  assert.ok(ui.Spacer().classList.contains('z-spacer'));
});

test('Cli copies its command', () => {
  const copied = [];
  const c = ui.Cli({ text: 'zaslon learn', onCopy: (t) => copied.push(t) });
  c.click();
  assert.deepEqual(copied, ['zaslon learn']);
  assert.equal(c.querySelector('code')?.textContent, 'zaslon learn');
});

test('Switch toggles aria-checked, reports and can be set', () => {
  const seen = [];
  const sw = ui.Switch({ label: 'Enable changes', onChange: (v) => seen.push(v) });
  assert.equal(sw.el.getAttribute('role'), 'switch');
  sw.el.click();
  assert.equal(sw.checked(), true);
  sw.el.click();
  assert.deepEqual(seen, [true, false]);
  sw.set(true);
  assert.equal(sw.el.getAttribute('aria-checked'), 'true');
});

test('Input: every kind, value and input events', () => {
  const seen = [];
  const text = ui.Input({ label: 'Name', value: 'a', onInput: (v) => seen.push(v) });
  assert.equal(text.value, 'a');
  text.value = 'b';
  fire(text, 'input');
  assert.deepEqual(seen, ['b']);
  assert.equal(ui.Input({ kind: 'textarea', label: 'Body', value: 'x' }).tagName, 'TEXTAREA');
  const select = /** @type {HTMLSelectElement} */ (ui.Input({ kind: 'select', label: 'Mode', options: ['one', 'two'], value: 'two' }));
  assert.equal(select.options.length, 2);
  assert.equal(select.value, 'two');
  const code = ui.Input({ kind: 'code', label: 'Code', maxLength: 6 });
  assert.equal(code.getAttribute('maxlength'), '6');
  assert.equal(code.getAttribute('inputmode'), 'numeric');
});

test('Field wraps a control with label and hint; Check reports changes', () => {
  const f = ui.Field({ label: 'Name', hint: 'Shown', control: ui.Input({ label: 'Name' }) });
  assert.equal(f.querySelector('span')?.textContent, 'Name');
  assert.equal(f.querySelector('small')?.textContent, 'Shown');
  const seen = [];
  const c = ui.Check({ label: 'Dry run', checked: true, onChange: (v) => seen.push(v) });
  const box = /** @type {HTMLInputElement} */ (c.querySelector('input'));
  assert.equal(box.checked, true);
  box.checked = false;
  fire(box, 'change');
  assert.deepEqual(seen, [false]);
});

test('Segmented: click, arrow keys wrap, Home and End', () => {
  const seen = [];
  const seg = ui.Segmented({ items: [{ value: 'a', label: 'A' }, { value: 'b', label: 'B' }, { value: 'c', label: 'C' }], value: 'a', onChange: (v) => seen.push(v) });
  const [a, b, c] = /** @type {HTMLElement[]} */ ([...seg.el.querySelectorAll('button')]);
  assert.equal(a.getAttribute('aria-pressed'), 'true');
  b.click();
  assert.equal(seg.value(), 'b');
  press(b, 'ArrowRight');
  assert.equal(seg.value(), 'c');
  press(c, 'ArrowRight');
  assert.equal(seg.value(), 'a');
  press(a, 'ArrowLeft');
  assert.equal(seg.value(), 'c');
  press(c, 'Home');
  assert.equal(seg.value(), 'a');
  press(a, 'End');
  assert.equal(seg.value(), 'c');
  assert.equal(press(a, 'x').defaultPrevented, false);
  assert.deepEqual(seen, ['b', 'c', 'a', 'c', 'a', 'c']);
});

test('Tabs: click, arrows, digits, layout writes the indicator properties', () => {
  const seen = [];
  const tabs = ui.Tabs({ items: [{ id: 'a', label: 'A' }, { id: 'b', label: 'B' }, { id: 'c', label: 'C' }], value: 'a', onChange: (v) => seen.push(v) });
  const [a, b] = /** @type {HTMLElement[]} */ ([...tabs.el.querySelectorAll('[role="tab"]')]);
  assert.equal(a.getAttribute('aria-selected'), 'true');
  press(a, 'ArrowRight');
  assert.equal(tabs.value(), 'b');
  press(b, '3');
  assert.equal(tabs.value(), 'c');
  press(b, '9');
  assert.equal(tabs.value(), 'c', 'a digit beyond the tabs is ignored');
  press(b, 'ArrowLeft');
  assert.equal(tabs.value(), 'a');
  b.click();
  assert.deepEqual(seen, ['b', 'c', 'a', 'b']);
  tabs.layout();
  const indicator = /** @type {HTMLElement} */ (tabs.el.querySelector('.z-tabs__indicator'));
  assert.ok(indicator.style.getPropertyValue('--_x') !== '' && indicator.style.getPropertyValue('--_w') !== '');
});

test('Skeleton rows follow the staircase widths', () => {
  const sk = ui.Skeleton({ rows: 3 });
  const rows = /** @type {HTMLElement[]} */ ([...sk.querySelectorAll('.z-skeleton')]);
  assert.deepEqual(rows.map((r) => r.style.getPropertyValue('--_w')), skeletonMod.WIDTHS.slice(0, 3).map((w) => `${w}%`));
});


test('Button: four variants, two sizes, loading and the label part', () => {
  for (const variant of /** @type {const} */ (['primary', 'secondary', 'ghost', 'danger'])) {
    const b = ui.Button({ label: 'Go', variant });
    assert.equal(b.dataset.variant, variant);
    assert.equal(b.querySelector('.z-button__label')?.textContent, 'Go');
  }
  assert.equal(ui.Button({ label: 'x' }).dataset.variant, 'secondary');
  assert.equal(ui.Button({ label: 'x', size: 'sm' }).dataset.size, 'sm');
  const busy = ui.Button({ label: 'x', loading: true });
  assert.ok(hasState(busy, 'loading'));
  assert.equal(busy.getAttribute('aria-busy'), 'true');
  const k = ui.Button({ label: 'x', kbd: 'a', icon: 'search', fill: true });
  assert.ok(k.querySelector('.z-kbd') && k.querySelector('.z-icon') && k.querySelector('.z-button__fill'));
  assert.equal(ui.Button({ label: 'x', href: '#/y', download: 'f.txt' }).tagName, 'A');
  assert.doesNotMatch(ui.Button({ label: 'Approve', write: true }).textContent ?? '', /[\u{1F512}\u{1F513}]/u, 'no padlock glyph');
});

test('Button: a write button runs at once without a gate, and waits for the gate while changes are off', () => {
  let ran = 0;
  const b = ui.Button({ label: 'Save', write: true, onClick: () => { ran += 1; } });
  b.click();
  assert.equal(ran, 1, 'no gate (a gallery or a component test): the click goes through');
  /** @type {(() => void)[]} */ const waiting = [];
  let armed = false;
  setWriteGate({ armed: () => armed, need: (resume) => void waiting.push(resume) });
  try {
    b.click();
    assert.equal(ran, 1, 'changes are off: the click asks the gate instead');
    assert.equal(waiting.length, 1);
    armed = true;
    waiting[0]();
    assert.equal(ran, 2, 'the interrupted action resumes once changes are on');
    b.click();
    assert.equal(ran, 3, 'armed: the click goes through');
    assert.equal(waiting.length, 1);
    ui.Button({ label: 'Read', onClick: () => { ran += 1; } }).click();
    assert.equal(ran, 4, 'a button without write never asks the gate');
  } finally {
    setWriteGate(null);
  }
});

test('Tabs: a column is a list of sub-pages that the vertical arrows move through, with no indicator', () => {
  const seen = [];
  const tabs = ui.Tabs({ dir: 'column', items: [{ id: 'a', label: 'A' }, { id: 'b', label: 'B' }], value: 'a', onChange: (v) => seen.push(v) });
  document.body.appendChild(tabs.el);
  assert.equal(tabs.el.dataset.dir, 'column');
  assert.equal(tabs.el.getAttribute('aria-orientation'), 'vertical');
  assert.equal(tabs.el.querySelector('.z-tabs__indicator'), null);
  const [a, b] = /** @type {HTMLElement[]} */ ([...tabs.el.querySelectorAll('.z-tabs__tab')]);
  a.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
  b.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'ArrowUp', bubbles: true }));
  assert.deepEqual(seen, ['b', 'a']);
});

test('Tabs: a count is the badge, the one place the colour for what waits is used', () => {
  const tabs = ui.Tabs({ items: [{ id: 'a', label: 'A', badge: 3 }, { id: 'b', label: 'B', badge: 0 }], value: 'a' });
  const [a, b] = /** @type {HTMLElement[]} */ ([...tabs.el.querySelectorAll('[role="tab"]')]);
  assert.equal(a.querySelector('.z-badge')?.getAttribute('data-tone'), 'human');
  assert.equal(a.querySelector('.z-badge')?.textContent, '3');
  assert.equal(b.querySelector('.z-badge'), null, 'a zero count shows nothing');
});
