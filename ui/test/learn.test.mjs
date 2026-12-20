import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { adminContext, settle } from './helpers/admin.mjs';
import { fakeClock, installDom } from './helpers/dom.mjs';
import { render as learn } from '../pages/learn.js';

/** @type {ReturnType<typeof installDom>} */
let dom;
/** @type {ReturnType<typeof fakeClock>} */
let clock;
beforeEach(() => { dom = installDom({ motion: 'off' }); clock = fakeClock(); window.location.hash = ''; });
afterEach(() => { clock.restore(); dom.restore(); });

const $ = (/** @type {ParentNode} */ root, /** @type {string} */ sel) => /** @type {HTMLElement} */ (root.querySelector(sel));
const $$ = (/** @type {ParentNode} */ root, /** @type {string} */ sel) => [...root.querySelectorAll(sel)].map((e) => /** @type {HTMLElement} */ (e));
const button = (/** @type {ParentNode} */ root, /** @type {string} */ label) => /** @type {HTMLButtonElement} */ ($$(root, 'button').find((b) => b.textContent?.trim().startsWith(label)));
const headerOf = (/** @type {any} */ ctx) => ctx.headers.at(-1);
const primaries = (/** @type {ParentNode} */ root) => $$(root, '.z-button[data-variant="primary"]');
/** Mounts a page into the document and lets its first loads settle. */
async function open(/** @type {(ctx: any) => { el: HTMLElement, destroy?: () => void }} */ mount, /** @type {any} */ ctx) {
  const page = mount(ctx);
  document.body.appendChild(page.el);
  await settle();
  return page;
}


test('learn: the card shows the exact approval as a diff, the chart and a collapsed evidence; Approve is the one primary', async () => {
  const ctx = adminContext();
  const page = await open(learn, ctx);
  assert.deepEqual($$(page.el, '.z-tabs__tab').map((b) => b.textContent), ['Suggestions3', 'Held back4', 'History']);
  const diff = $(page.el, '.z-codeblock__pre[data-variant="diff"]');
  assert.match(diff.textContent ?? '', /\+ {2}- kind: learned approval \(time limited\)/);
  assert.ok($$(diff, '.z-codeblock__line[data-state~="add"]').length >= 4, 'added lines are marked');
  assert.ok($(page.el, '.z-chart'), 'the asks per day chart stays');
  assert.match(page.el.textContent ?? '', /Watched for 7 days or 20 calls/);
  const evidence = $$(page.el, '.z-section').find((x) => /Evidence/.test(x.textContent ?? ''));
  assert.equal(evidence?.querySelector('.z-section__head')?.getAttribute('aria-expanded'), 'false');
  assert.deepEqual(primaries(page.el).map((b) => b.textContent?.replace(/\s+/g, ' ').trim().startsWith('Approve')), [true], 'one primary');
  assert.equal(ctx.headers.length, 0, 'the plain page header stays');
  page.destroy?.();
});

test('learn: Approve asks for the confirmation, leaves at once and is sent after the undo window', async () => {
  const ctx = adminContext();
  const page = await open(learn, ctx);
  const first = $(page.el, '.z-card .z-card__header h2').textContent;
  clock.tick(700);
  button($(page.el, '.z-card'), 'Approve').click();
  await settle();
  assert.equal(ctx.confirms.length, 1);
  assert.notEqual($(page.el, '.z-card .z-card__header h2').textContent, first, 'the next suggestion is open');
  assert.equal((await ctx.admin.learn()).suggestions.length, 3, 'not sent yet');
  clock.tick(10000);
  await settle();
  const state = await ctx.admin.learn();
  assert.ok(state.approvals.some((/** @type {any} */ a) => a.suggestion === 'ln-1'));
  page.destroy?.();
});

test('learn: Dismiss can be undone, and otherwise is sent as a dismissal', async () => {
  const ctx = adminContext();
  const page = await open(learn, ctx);
  button($(page.el, '.z-card'), 'Dismiss').click();
  ctx.toasts.at(-1).options.undo();
  assert.match(ctx.toasts.at(-1).message, /Undone/);
  assert.ok($(page.el, '.z-card'), 'the card is back');
  clock.tick(10000);
  await settle();
  assert.equal((await ctx.admin.learn()).dismissed.length, 0, 'an undone dismissal is never sent');
  button($(page.el, '.z-card'), 'Dismiss').click();
  clock.tick(10000);
  await settle();
  const state = await ctx.admin.learn();
  assert.ok(!state.suggestions.some((/** @type {any} */ s) => s.id === 'ln-1'));
  assert.equal(state.dismissed.length, 1);
  page.destroy?.();
});

test('learn: Later moves the card to the end, the pager steps, and a decision leaves the pager at one', async () => {
  const ctx = adminContext();
  const page = await open(learn, ctx);
  const title = () => $(page.el, '.z-card .z-card__header h2').textContent;
  const first = title();
  assert.match(page.el.textContent ?? '', /1 of 3/);
  button(page.el, 'Next').click();
  assert.match(page.el.textContent ?? '', /2 of 3/);
  button(page.el, 'Previous').click();
  button($(page.el, '.z-card'), 'Later').click();
  assert.notEqual(title(), first);
  assert.match(ctx.toasts.at(-1).message, /Moved to the end/);
  assert.equal((await ctx.admin.learn()).suggestions.length, 3, 'Later writes nothing');
  page.destroy?.();
});

test('learn: Held back and History are tabs in the route, with their own empty states', async () => {
  const page = await open(learn, adminContext({ params: { tab: 'held' } }));
  assert.match(page.el.textContent ?? '', /A shape is suggested after repeated asks/);
  assert.ok($$(page.el, '.z-table tbody tr').length >= 1);
  page.destroy?.();
  const ctx = adminContext({ params: { tab: 'history' } });
  const history = await open(learn, ctx);
  assert.match(history.el.textContent ?? '', /pnpm install/, 'the learned approval is listed');
  assert.match(history.el.textContent ?? '', /Active/);
  history.destroy?.();
});

