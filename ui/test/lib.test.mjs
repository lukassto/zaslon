import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { h, s, append, clear, toggleState, hasState, setLocal, retrigger } from '../lib/dom.js';
import { motionOn, motionFull } from '../lib/motion.js';
import { formatLeft, formatShare, formatCount } from '../lib/format.js';
import { clock, useClock } from '../lib/clock.js';
import { digitIndex, roveIndex } from '../lib/keys.js';
import { AUTOSAVE_MS, createAutosave } from '../lib/autosave.js';

/** @type {ReturnType<typeof installDom>} */
let dom;
beforeEach(() => { dom = installDom(); });
afterEach(() => dom.restore());

test('h builds elements from props and never parses markup', () => {
  const el = h('div', { class: 'z-demo', data: { fooBar: 'x', on: true, off: false, none: undefined }, attrs: { role: 'note', hidden: false }, text: '<b>x</b>' });
  assert.equal(el.className, 'z-demo');
  assert.equal(el.getAttribute('data-foo-bar'), 'x');
  assert.equal(el.getAttribute('data-on'), '');
  assert.equal(el.hasAttribute('data-off'), false);
  assert.equal(el.hasAttribute('data-none'), false);
  assert.equal(el.getAttribute('role'), 'note');
  assert.equal(el.textContent, '<b>x</b>');
  assert.ok(el.querySelector('b') === null);
});

test('h wires listeners and children of every kind', () => {
  let clicks = 0;
  const el = h('button', { on: { click: () => { clicks += 1; } } }, ['a', 1, null, undefined, false, [h('i'), 'b']]);
  el.click();
  assert.equal(clicks, 1);
  assert.equal(el.textContent, 'a1b');
  assert.equal(el.children.length, 1);
});

test('s creates namespaced SVG elements', () => {
  const svg = s('svg', { attrs: { viewBox: '0 0 1 1' } }, s('path', { attrs: { d: 'M0 0' } }));
  assert.equal(svg.namespaceURI, 'http://www.w3.org/2000/svg');
  assert.equal(svg.firstElementChild?.tagName.toLowerCase(), 'path');
});

test('append and clear', () => {
  const el = h('div');
  append(el, ['x', [h('span')]]);
  assert.equal(el.childNodes.length, 2);
  clear(el);
  assert.equal(el.childNodes.length, 0);
});

test('toggleState keeps a space separated list', () => {
  const el = h('div');
  assert.equal(toggleState(el, 'open'), true);
  toggleState(el, 'on', true);
  assert.equal(el.getAttribute('data-state'), 'open on');
  assert.ok(hasState(el, 'on'));
  assert.equal(toggleState(el, 'open', false), false);
  assert.equal(el.getAttribute('data-state'), 'on');
  toggleState(el, 'on', false);
  assert.equal(el.hasAttribute('data-state'), false);
});

test('setLocal sets only a component-local custom property', () => {
  const el = h('div');
  setLocal(el, 'grow', 3);
  assert.equal(el.style.getPropertyValue('--_grow'), '3');
});

test('retrigger turns a state off and on again', () => {
  const el = h('div');
  retrigger(el, 'tick');
  assert.ok(hasState(el, 'tick'));
});

test('motionOn and motionFull follow data-motion and the system setting', () => {
  assert.equal(motionOn(), true);
  assert.equal(motionFull(), true);
  document.documentElement.dataset.motion = 'reduced';
  assert.equal(motionOn(), true);
  assert.equal(motionFull(), false);
  document.documentElement.dataset.motion = 'off';
  assert.equal(motionOn(), false);
  dom.restore();
  dom = installDom({ reducedMotion: true });
  assert.equal(motionOn(), false, 'system asks for less');
  document.documentElement.dataset.motion = 'full';
  assert.equal(motionOn(), true, 'the theme can force full motion');
});

test('formatLeft, formatShare and formatCount', () => {
  assert.equal(formatLeft(0), 'expired');
  assert.equal(formatLeft(65_000), '01:05');
  assert.equal(formatLeft(3_725_000), '1h 02m');
  assert.equal(formatShare(1, 1000), '<1%');
  assert.equal(formatShare(0, 10), '0%');
  assert.equal(formatShare(1, 3), '33%');
  assert.equal(formatCount(1234), '1,234');
});

test('the fake clock runs timers in order and restores the real one', () => {
  const real = clock();
  const fake = fakeClock();
  const order = [];
  fake.setTimeout(() => order.push('b'), 20);
  fake.setTimeout(() => order.push('a'), 10);
  const id = fake.setInterval(() => order.push('i'), 15);
  fake.tick(30);
  fake.clearInterval(id);
  assert.deepEqual(order, ['a', 'i', 'b', 'i']);
  assert.equal(fake.pending(), 0);
  fake.restore();
  assert.equal(clock(), real);
  const restore = useClock(fake);
  assert.equal(clock(), fake);
  restore();
});

test('roveIndex wraps and digitIndex stays in range', () => {
  assert.equal(roveIndex('ArrowRight', 2, 3), 0);
  assert.equal(roveIndex('ArrowLeft', 0, 3), 2);
  assert.equal(roveIndex('Home', 2, 3), 0);
  assert.equal(roveIndex('End', 0, 3), 2);
  assert.equal(roveIndex('x', 0, 3), null);
  assert.equal(digitIndex('2', 3), 1);
  assert.equal(digitIndex('4', 3), null);
  assert.equal(digitIndex('0', 3), null);
  assert.equal(digitIndex('a', 3), null);
});

test('projectName is the last folder of a directory', async () => {
  const { projectName } = await import('../lib/audit.js');
  assert.deepEqual(['~/work/payments-api', '/a/b/', 'solo', '', undefined].map(projectName), ['payments-api', 'b', 'solo', '', '']);
});

test('lineDiff: marks added and removed lines with one line of context, and an unchanged file has none', async () => {
  const { lineDiff } = await import('../lib/linediff.js');
  assert.deepEqual(lineDiff('a\nb\nc', 'a\nb\nc'), []);
  assert.deepEqual(lineDiff('a\nb\nc\nd\ne', 'a\nb\nX\nd\ne'), [[' ', 'b'], ['-', 'c'], ['+', 'X'], [' ', 'd']]);
  assert.deepEqual(lineDiff('a', 'a\nb'), [[' ', 'a'], ['+', 'b']]);
  const big = Array.from({ length: 1600 }, (_, i) => `l${i}`).join('\n');
  assert.equal(lineDiff(big, `${big}\nx`).some(([m]) => m === '-'), true, 'a file too large to compare is shown as replaced');
});

test('autosave: runs once after the pause, restarts the pause on each edit, flushes at once and never overlaps itself', async () => {
  const fake = fakeClock();
  const runs = [];
  let release = () => {};
  const auto = createAutosave(() => new Promise((resolve) => { runs.push(runs.length); release = () => resolve(undefined); }));
  auto.schedule();
  fake.tick(AUTOSAVE_MS - 1);
  auto.schedule();
  fake.tick(AUTOSAVE_MS - 1);
  assert.equal(runs.length, 0, 'the pause starts again with every edit');
  fake.tick(1);
  assert.equal(runs.length, 1);
  auto.schedule();
  fake.tick(AUTOSAVE_MS);
  assert.equal(runs.length, 1, 'an edit during a save waits for it');
  release();
  await new Promise((r) => setImmediate(r));
  fake.tick(AUTOSAVE_MS);
  assert.equal(runs.length, 2, 'and then runs once more');
  release();
  await new Promise((r) => setImmediate(r));
  auto.schedule();
  const flushed = auto.flush();
  release();
  await flushed;
  assert.equal(runs.length, 3, 'flush does not wait for the pause');
  fake.restore();
});
