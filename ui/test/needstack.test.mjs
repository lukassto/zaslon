import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { ui } from '../index.js';
import { entry } from '../manifest.js';
import { hasState } from '../lib/dom.js';
import { ARM_MS, UNDO_MS } from '../components/needstack/index.js';
import { Queue } from '../components/needstack/queue.js';

/** @type {ReturnType<typeof installDom>} */
let dom;
/** @type {ReturnType<typeof fakeClock>} */
let clock;
beforeEach(() => { dom = installDom(); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

/** Items of the sample, extended to n. @param {number} n */
function makeItems(n) {
  const base = /** @type {any[]} */ (entry('needstack').sample.items);
  return Array.from({ length: n }, (_, i) => ({ ...base[i % base.length], id: `i${i}`, title: `Decision ${i}`, apply: () => applied.push(`i${i}`), drop: () => dropped.push(`i${i}`) }));
}
/** @type {string[]} */ let applied = [];
/** @type {string[]} */ let dropped = [];
beforeEach(() => { applied = []; dropped = []; });

/**
 * @param {number} n
 * @param {{ confirm?: (item: any) => Promise<boolean> }} [over]
 */
function setup(n, over = {}) {
  let items = makeItems(n);
  const notices = [];
  const finalized = [];
  const details = [];
  const consoles = [];
  const stack = ui.NeedStack({
    getItems: () => items,
    confirm: over.confirm ?? (() => Promise.resolve(true)),
    notify: (message, options) => notices.push({ message, ...options }),
    onFinalized: (kind, item) => finalized.push([kind, item.id]),
    onDetails: (item) => details.push(item.id),
    onConsole: (item) => consoles.push(item.id),
    cli: ui.Cli({ text: 'zaslon learn' }),
  });
  document.body.appendChild(stack.el);
  return { stack, notices, finalized, details, consoles, setItems: (/** @type {any[]} */ next) => { items = next; } };
}
const text = (/** @type {Element} */ el, /** @type {string} */ sel) => el.querySelector(sel)?.textContent;
const openWraps = (/** @type {Element} */ el) => [...el.querySelectorAll('.z-needstack__wrap')].filter((w) => hasState(/** @type {HTMLElement} */ (w), 'open')).map((w) => /** @type {HTMLElement} */ (w).dataset.id);
const tick = async (/** @type {number} */ ms) => { clock.tick(ms); await Promise.resolve(); };

test('Queue: order, front, arming delay', () => {
  const items = makeItems(3);
  const q = new Queue(items, { now: () => clock.now(), armMs: ARM_MS });
  assert.deepEqual(q.visible(), ['i0', 'i1', 'i2']);
  assert.equal(q.retarget(), true);
  assert.equal(q.frontId(), 'i0');
  assert.equal(q.ready(), false);
  clock.tick(ARM_MS);
  assert.equal(q.ready(), true);
  assert.equal(q.retarget(), false, 'the same front does not re-arm');
});

test('Queue: begin, cancel, finish and later', () => {
  const q = new Queue(makeItems(3), { now: () => clock.now(), armMs: ARM_MS });
  q.retarget();
  assert.equal(q.begin('dismiss')?.id, 'i0');
  assert.deepEqual(q.visible(), ['i1', 'i2']);
  assert.equal(q.inflightCount(), 1);
  assert.equal(q.isInflight('i0'), true);
  q.cancel('i0');
  assert.deepEqual(q.visible(), ['i0', 'i1', 'i2']);
  q.begin('later');
  q.finish('i0', 'later');
  assert.deepEqual(q.visible(), ['i1', 'i2', 'i0'], 'later goes to the back');
  q.retarget();
  q.begin('approve');
  q.finish('i1', 'approve');
  assert.deepEqual(q.visible(), ['i2', 'i0']);
  assert.equal(q.items.has('i1'), false);
  assert.equal(new Queue([], { now: () => 0, armMs: 0 }).begin('later'), null);
});

test('Queue: sync adds, removes and never brings back a decided item', () => {
  const all = makeItems(3);
  const q = new Queue(all.slice(0, 2), { now: () => clock.now(), armMs: ARM_MS });
  q.retarget();
  const r1 = q.sync(all);
  assert.deepEqual(r1.added.map((i) => i.id), ['i2']);
  q.begin('dismiss');
  const r2 = q.sync(all.slice(1));
  assert.deepEqual(r2.removed, [], 'an item in its undo window is kept');
  q.finish('i0', 'dismiss');
  const r3 = q.sync(all);
  assert.deepEqual(r3.added, [], 'a decided item stays gone');
  assert.deepEqual(q.visible(), ['i1', 'i2']);
});

test('Queue: paging shows the next and the previous card as a ring and decides nothing', () => {
  const q = new Queue(makeItems(3), { now: () => clock.now(), armMs: ARM_MS });
  q.retarget();
  assert.deepEqual(q.position(), { index: 1, total: 3 });
  assert.equal(q.page(1), true);
  q.retarget();
  assert.deepEqual([q.frontId(), q.position()], ['i1', { index: 1, total: 3 }]);
  assert.deepEqual(q.visible(), ['i1', 'i2', 'i0'], 'the one that was shown goes to the back');
  assert.equal(q.page(-1), true);
  q.retarget();
  assert.deepEqual(q.visible(), ['i0', 'i1', 'i2'], 'previous brings the last one to the front again');
  assert.equal(q.inflightCount(), 0, 'nothing was decided');
  const one = new Queue(makeItems(1), { now: () => clock.now(), armMs: ARM_MS });
  one.retarget();
  assert.equal(one.page(1), false, 'a single card has nowhere to go');
  assert.deepEqual(new Queue([], { now: () => 0, armMs: 0 }).position(), { index: 0, total: 0 });
});

test('NeedStack: first card opens, the count and the pager show where you are', () => {
  const { stack } = setup(3);
  assert.equal(text(stack.el, '.z-needstack__position'), '1 of 3');
  assert.equal(text(stack.el, '.z-needstack__head .z-badge'), '3', 'the count of what waits is the one lime place');
  assert.deepEqual(openWraps(stack.el), ['i0']);
  assert.equal(stack.el.querySelector('.z-needstack__keys'), null, 'the key legend is in the status bar');
  assert.equal(stack.el.querySelector('.z-needcard .z-kbd'), null, 'no key caps inside the buttons');
  assert.equal(/** @type {HTMLElement} */ (stack.el.querySelector('.z-allclear')).hidden, true);
  assert.equal(stack.front()?.id, 'i0');
});

test('NeedStack: arrows and the chevrons page the cards, a single card has no pager', () => {
  const { stack, finalized } = setup(3);
  const pager = /** @type {HTMLElement} */ (stack.el.querySelector('.z-needstack__pager'));
  assert.equal(pager.hidden, false);
  /** @type {HTMLElement} */ (pager.querySelector('[aria-label="Next"]')).click();
  assert.deepEqual(openWraps(stack.el), ['i1']);
  assert.equal(stack.handleKey('ArrowLeft'), true);
  assert.deepEqual(openWraps(stack.el), ['i0']);
  assert.equal(stack.handleKey('ArrowLeft'), true);
  assert.deepEqual(openWraps(stack.el), ['i2'], 'the pager is a ring');
  assert.equal(text(stack.el, '.z-needstack__position'), '1 of 3');
  assert.deepEqual([stack.pending(), finalized], [0, []], 'paging decides nothing');
  const alone = setup(1).stack;
  assert.equal(/** @type {HTMLElement} */ (alone.el.querySelector('.z-needstack__pager')).hidden, true);
  assert.equal(alone.handleKey('ArrowRight'), true);
});

test('NeedStack: a card that cannot be approved in place opens its page on a', () => {
  const { notices } = setup(1);
  const open = ui.NeedStack({ getItems: () => [{ ...makeItems(1)[0], actions: ['open', 'later'] }], confirm: () => Promise.resolve(true), notify: (message) => notices.push({ message }), onOpen: (item) => notices.push({ opened: item.id }) });
  document.body.appendChild(open.el);
  assert.equal(open.el.querySelector('.z-needcard__approve')?.textContent, 'Open');
  assert.equal(open.handleKey('a'), true);
  assert.deepEqual(notices.map((n) => n.opened ?? /Opened the page/.test(n.message)), [true, 'i0']);
  assert.equal(applied.length, 0);
});

test('NeedStack: approve is locked while arming, then confirms and starts the undo window', async () => {
  const confirmed = [];
  const { stack, notices } = setup(2, { confirm: (item) => { confirmed.push(item.id); return Promise.resolve(true); } });
  const card = /** @type {HTMLElement} */ (stack.el.querySelector('.z-needcard'));
  assert.ok(hasState(card, 'arming'));
  assert.equal(stack.ready(), false);
  assert.equal(stack.act('approve'), false);
  assert.ok(hasState(card, 'shake'), 'the card shakes with full motion');
  assert.match(notices.at(-1)?.message ?? '', /Just a moment/);
  assert.deepEqual(confirmed, []);
  await tick(ARM_MS);
  assert.equal(hasState(card, 'arming'), false);
  assert.equal(stack.ready(), true);
  stack.act('approve');
  await tick(0);
  assert.deepEqual(confirmed, ['i0']);
  assert.equal(stack.pending(), 1);
  assert.deepEqual(openWraps(stack.el), ['i1'], 'the next card unfolds');
  assert.equal(text(stack.el, '.z-needstack__position'), '1 of 1');
  assert.equal(stack.el.querySelectorAll('.z-resolved__line').length, 1);
  assert.match(text(stack.el, '.z-allclear__sub') ?? '', /1 decision will be sent/);
  const notice = notices.at(-1);
  assert.equal(notice?.life, UNDO_MS);
  assert.equal(typeof notice?.undo, 'function');
  assert.deepEqual(applied, [], 'nothing is sent inside the undo window');
});

test('NeedStack: a declined confirmation changes nothing', async () => {
  const { stack } = setup(2, { confirm: () => Promise.resolve(false) });
  await tick(ARM_MS);
  stack.act('approve');
  await tick(0);
  assert.equal(stack.pending(), 0);
  assert.deepEqual(openWraps(stack.el), ['i0']);
});

test('NeedStack: undo inside the window restores the card and sends nothing', async () => {
  const { stack, notices } = setup(2);
  await tick(ARM_MS);
  stack.act('dismiss');
  assert.equal(stack.pending(), 1);
  await tick(UNDO_MS - 1);
  /** @type {HTMLElement} */ (stack.el.querySelector('.z-resolved .z-link')).click();
  assert.equal(stack.pending(), 0);
  assert.deepEqual(openWraps(stack.el), ['i0']);
  assert.match(notices.at(-1)?.message ?? '', /Undone/);
  await tick(UNDO_MS * 2);
  assert.deepEqual(dropped, []);
  assert.deepEqual(applied, []);
  assert.equal(clock.pending(), 0, 'no timer is left behind');
});

test('NeedStack: undo through the toast works once', async () => {
  const { stack, notices } = setup(2);
  await tick(ARM_MS);
  stack.act('dismiss');
  const undo = notices.at(-1)?.undo;
  undo?.();
  assert.equal(stack.pending(), 0);
  const before = notices.length;
  undo?.();
  assert.equal(notices.length, before, 'a second undo does nothing');
});

test('NeedStack: after the window the decision is final and reported', async () => {
  const { stack, finalized } = setup(3);
  await tick(ARM_MS);
  stack.act('dismiss');
  await tick(UNDO_MS);
  assert.deepEqual(dropped, ['i0']);
  assert.deepEqual(finalized, [['dismiss', 'i0']]);
  assert.equal(stack.pending(), 0);
  assert.equal(stack.el.querySelectorAll('.z-needstack__wrap').length, 2, 'the decided card is removed');
  await tick(ARM_MS);
  stack.act('approve');
  await tick(0);
  await tick(UNDO_MS);
  assert.deepEqual(applied, ['i1']);
  assert.deepEqual(finalized.at(-1), ['approve', 'i1']);
  await tick(400);
  assert.equal(stack.el.querySelectorAll('.z-resolved__line').length, 0);
});

test('NeedStack: later moves the card to the back', async () => {
  const { stack, finalized } = setup(3);
  await tick(ARM_MS);
  stack.act('later');
  await tick(UNDO_MS);
  assert.deepEqual(finalized, [], 'later is not a final decision');
  assert.deepEqual(openWraps(stack.el), ['i1']);
  assert.equal(text(stack.el, '.z-needstack__position'), '1 of 3');
});

test('NeedStack: the last decision shows the all-clear state', async () => {
  const { stack } = setup(1);
  await tick(ARM_MS);
  stack.act('dismiss');
  const allclear = /** @type {HTMLElement} */ (stack.el.querySelector('.z-allclear'));
  assert.equal(allclear.hidden, false, 'shown while the decision waits');
  assert.match(text(stack.el, '.z-allclear__sub') ?? '', /1 decision will be sent/);
  assert.equal(/** @type {HTMLElement} */ (stack.el.querySelector('.z-needstack__stage')).hidden, true);
  assert.equal(/** @type {HTMLElement} */ (stack.el.querySelector('.z-needstack__head .z-badge')).hidden, true);
  assert.equal(text(stack.el, '.z-needstack__position'), '');
  await tick(UNDO_MS);
  assert.equal(text(stack.el, '.z-allclear__sub'), '');
});

test('NeedStack: shortcuts reach the front card only', async () => {
  const { stack, details, consoles } = setup(3);
  assert.equal(stack.handleKey('x'), false);
  assert.equal(stack.handleKey('e'), true);
  assert.equal(stack.handleKey('C'), true);
  assert.deepEqual([details, consoles], [['i0'], ['i0']]);
  await tick(ARM_MS);
  assert.equal(stack.handleKey('l'), true);
  assert.equal(stack.pending(), 1);
  assert.equal(stack.handleKey('d'), true);
  assert.equal(stack.pending(), 2);
  assert.equal(stack.handleKey('a'), true, 'the next card is still arming');
  assert.equal(stack.pending(), 2);
  await tick(0);
  stack.destroy();
  assert.equal(clock.pending(), 0, 'destroy clears every timer');
});

test('NeedStack: clicking the card opens details', () => {
  const { stack, details } = setup(1);
  /** @type {HTMLElement} */ (stack.el.querySelector('.z-needcard__intent')).click();
  /** @type {HTMLElement} */ (stack.el.querySelector('.z-needcard__evidence')).click();
  assert.deepEqual(details, ['i0', 'i0']);
});

test('NeedStack: sync adds new items and drops vanished ones', () => {
  const { stack, setItems } = setup(2);
  setItems([...makeItems(2), { ...makeItems(1)[0], id: 'extra', title: 'Extra' }]);
  stack.sync();
  assert.equal(text(stack.el, '.z-needstack__position'), '1 of 3');
  setItems(makeItems(2).slice(1));
  stack.sync();
  assert.equal(text(stack.el, '.z-needstack__position'), '1 of 1');
  assert.deepEqual(openWraps(stack.el), ['i1']);
  stack.destroy();
  setItems([]);
  stack.sync();
  assert.equal(text(stack.el, '.z-needstack__position'), '1 of 1', 'a destroyed stack ignores sync');
});

test('NeedStack with reduced motion: no shake, no counter tick, same decisions', async () => {
  dom.restore();
  dom = installDom({ motion: 'reduced' });
  const { stack } = setup(3);
  const card = /** @type {HTMLElement} */ (stack.el.querySelector('.z-needcard'));
  stack.act('approve');
  assert.equal(hasState(card, 'shake'), false);
  await tick(ARM_MS);
  stack.act('dismiss');
  assert.equal(hasState(/** @type {HTMLElement} */ (stack.el.querySelector('.z-needstack__position')), 'tick'), false);
  await tick(UNDO_MS);
  assert.deepEqual(dropped, ['i0']);
});

test('NeedStack with full motion ticks the counter when it changes', async () => {
  const { stack } = setup(3);
  await tick(ARM_MS);
  stack.act('dismiss');
  assert.ok(hasState(/** @type {HTMLElement} */ (stack.el.querySelector('.z-needstack__position')), 'tick'));
});

test('NeedStack with the system asking for less motion behaves like reduced motion', async () => {
  dom.restore();
  dom = installDom({ reducedMotion: true });
  const { stack } = setup(2);
  const card = /** @type {HTMLElement} */ (stack.el.querySelector('.z-needcard'));
  stack.act('approve');
  assert.equal(hasState(card, 'shake'), false);
});

test('NeedCard: buttons report their decision; types without a sample show no command', () => {
  const seen = [];
  const item = makeItems(1)[0];
  const card = ui.NeedCard({ item, onAct: (k) => seen.push(k) });
  const [dismiss, later, approve] = /** @type {HTMLElement[]} */ ([...card.querySelectorAll('.z-needcard__options button')]);
  dismiss.click();
  later.click();
  approve.click();
  assert.deepEqual(seen, ['dismiss', 'later', 'approve']);
  assert.ok(approve.hasAttribute('data-write'));
  assert.ok(card.querySelector('pre.z-codeblock'));
  const health = ui.NeedCard({ item: { ...item, type: 'health' }, onAct: () => {} });
  assert.ok(health.querySelector('pre') === null);
  assert.equal(health.querySelector('.z-needcard__kick')?.getAttribute('data-state'), 'health');
});
