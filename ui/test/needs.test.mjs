import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { answerDialog, flush, makeContext, spyApi } from './helpers/app.mjs';
import { render, greetingText } from '../pages/overview.js';
import { ARM_MS, UNDO_MS } from '../components/needstack/index.js';
import { hasState } from '../lib/dom.js';

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => { dom = installDom(); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

/**
 * The overview with changes enabled, as a person who already confirmed the switch. Cards that are decided on their own
 * page are snoozed, so the stack holds the two learn suggestions.
 */
async function setup() {
  const spy = spyApi();
  for (const n of (await spy.api.needs()).filter((x) => x.kind !== 'learn_suggestion')) spy.fake.server.state.snoozed.add(n.id);
  const ctx = makeContext({ api: spy.api });
  await ctx.needs.refresh();
  const enable = ctx.guard.toggle(true);
  await answerDialog(clock);
  await enable;
  const page = await render(ctx);
  document.body.appendChild(page.el);
  return { spy, ctx, page };
}

/** Messages of the toasts on screen, oldest first. */
const shown = () => [...document.querySelectorAll('.z-toast__message')].map((m) => m.textContent);
const frontTitle = () => document.querySelector('.z-needstack__wrap[data-state~="open"] .z-needcard__intent')?.textContent;

test('Overview greeting counts what waits and changes with the time of day', () => {
  const at = (/** @type {number} */ h) => new Date(2026, 11, 10, h).getTime();
  assert.equal(greetingText(0, at(9)), 'Good morning. Nothing is waiting for a decision.');
  assert.equal(greetingText(1, at(14)), 'Good afternoon. 1 decision can use your attention, none is urgent.');
  assert.equal(greetingText(6, at(20)), 'Good evening. 6 decisions can use your attention, none is urgent.');
});

test('Needs you: approve is locked for 600 ms, then asks, collapses to a line and is sent only after the undo window', async () => {
  const { spy, ctx, page } = await setup();
  const total = ctx.needs.count();
  assert.equal(total, 2);
  const first = frontTitle();
  assert.equal(page.handleKey?.('a'), true);
  assert.equal(ctx.toasts.at(-1)?.[0], 'Just a moment: approve unlocks 0.6 s after a card appears.');
  assert.equal(document.querySelector('dialog.z-dialog'), null, 'no dialog while the lock holds');
  clock.tick(ARM_MS);
  page.handleKey?.('a');
  assert.equal(await answerDialog(clock), '');
  assert.ok(document.querySelector('.z-resolved__line'), 'a one-line confirmation takes the card place');
  assert.notEqual(frontTitle(), first, 'the next card unfolds');
  assert.equal(spy.calls.filter(([n]) => n === 'decideNeed').length, 0, 'nothing is sent inside the undo window');
  clock.tick(UNDO_MS);
  await flush();
  assert.deepEqual(spy.calls.filter(([n]) => n === 'decideNeed').map(([, a]) => [/** @type {any} */ (a[0]).kind, a[1]]), [['learn_suggestion', 'approve']]);
  assert.equal(ctx.needs.count(), total - 1);
  assert.match(document.querySelector('.z-greeting')?.textContent ?? '', /1 decision can use your attention/);
  assert.ok(ctx.guard.graceLeft() > 0, 'the answer of the server opened the remembered confirmation');
});

test('Needs you: undo inside the window sends nothing and brings the card back', async () => {
  const { spy, ctx, page } = await setup();
  clock.tick(ARM_MS);
  const first = frontTitle();
  page.handleKey?.('d');
  assert.notEqual(frontTitle(), first);
  /** @type {HTMLElement} */ (document.querySelector('.z-resolved__line .z-link')).click();
  assert.equal(frontTitle(), first);
  clock.tick(UNDO_MS * 2);
  await flush();
  assert.equal(spy.calls.filter(([n]) => n === 'decideNeed').length, 0);
  assert.equal(ctx.toasts.at(-1)?.[0], 'Undone. Nothing was sent.');
});

test('Needs you: dismiss is sent as dismiss, later keeps the item and moves it to the back', async () => {
  const { spy, ctx, page } = await setup();
  clock.tick(ARM_MS);
  const total = ctx.needs.count();
  const first = frontTitle();
  page.handleKey?.('l');
  clock.tick(UNDO_MS);
  await flush();
  assert.equal(ctx.needs.count(), total, 'later decides nothing');
  assert.notEqual(frontTitle(), first);
  const second = frontTitle();
  clock.tick(ARM_MS);
  page.handleKey?.('d');
  clock.tick(UNDO_MS);
  await flush();
  assert.deepEqual(spy.calls.filter(([n]) => n === 'decideNeed').map(([, a]) => a[1]), ['dismiss']);
  assert.ok(hasState(/** @type {HTMLElement} */ (document.querySelector('.z-needstack__wrap[data-state~="open"]')), 'open'));
  assert.notEqual(frontTitle(), second);
});

test('Needs you: while read-only, approve explains instead of asking', async () => {
  const spy = spyApi();
  for (const n of (await spy.api.needs()).filter((x) => x.kind !== 'learn_suggestion')) spy.fake.server.state.snoozed.add(n.id);
  const ctx = makeContext({ api: spy.api });
  await ctx.needs.refresh();
  const page = await render(ctx);
  document.body.appendChild(page.el);
  clock.tick(ARM_MS);
  page.handleKey?.('a');
  await flush();
  assert.equal(shown().at(-1), 'Read-only. Switch on "Enable changes" first.');
  assert.equal(document.querySelector('dialog.z-dialog'), null);
  assert.equal(ctx.needs.count(), 2);
});

test('Needs you: a card that is decided on its own page shows Open, goes there without a dialog and offers only what the server allows', async () => {
  const ctx = makeContext();
  await ctx.needs.refresh();
  const page = await render(ctx);
  document.body.appendChild(page.el);
  assert.match(document.querySelector('.z-needstack__wrap[data-state~="open"] .z-needcard__approve')?.textContent ?? '', /^Open/);
  assert.equal(document.querySelector('.z-needstack__wrap[data-state~="open"] .z-needcard__dismiss'), null, 'the server offers no dismiss for this card');
  clock.tick(ARM_MS);
  page.handleKey?.('a');
  await flush();
  assert.deepEqual(ctx.went.at(-1), ['approvals', undefined]);
  assert.equal(document.querySelector('dialog.z-dialog'), null);
  assert.equal(document.querySelector('.z-resolved__line'), null, 'nothing is sent, nothing to undo');
  page.handleKey?.('d');
  assert.equal(document.querySelector('.z-resolved__line'), null, 'a decision the card does not offer is ignored');
  const kinds = [...document.querySelectorAll('.z-needcard__kick')].map((k) => k.textContent);
  assert.ok(kinds.includes('Release suspended') && kinds.includes('Learn suggestion') && kinds.includes('Health problem'));
  page.destroy?.();
});

test('Needs you: e opens the details of the front card, c is left to the shell, the console subject is the card', async () => {
  const { ctx, page } = await setup();
  page.handleKey?.('e');
  assert.equal(ctx.opened.length, 1);
  assert.equal(ctx.opened[0].cmd, 'pnpm install --frozen-lockfile', 'the console subject is the command shape of the suggestion');
  assert.equal(page.handleKey?.('c'), false);
  assert.equal(page.consoleSubject?.()?.id, ctx.opened[0].id);
  assert.equal(page.handleKey?.('x'), false);
});

test('Needs you: a decision the server refuses comes back with a notice', async () => {
  const { spy, ctx, page } = await setup();
  const real = spy.api.decideNeed;
  spy.api.decideNeed = async () => ({ ok: false, error: 'Not allowed.' });
  clock.tick(ARM_MS);
  const total = ctx.needs.count();
  page.handleKey?.('d');
  clock.tick(UNDO_MS);
  await flush();
  assert.ok(shown().includes('Not allowed.'));
  assert.equal(ctx.needs.count(), total, 'the item is back');
  spy.api.decideNeed = real;
});
