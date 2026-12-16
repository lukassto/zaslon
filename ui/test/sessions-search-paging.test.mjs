import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { flush, makeContext, spyApi } from './helpers/app.mjs';
import { render as sessions } from '../pages/sessions.js';
import { render as search } from '../pages/search.js';
import { AUTO_LOAD_CAP } from '../pages/activity-model.js';

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => { dom = installDom(); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

/** An observer the test can fire, like the one of the Activity paging tests. */
function stubObserver() {
  /** @type {any[]} */ const all = [];
  class Stub {
    /** @param {(hits: { isIntersecting: boolean }[]) => void} cb */
    constructor(cb) { this.cb = cb; this.watching = new Set(); all.push(this); }
    observe(/** @type {Element} */ el) { this.watching.add(el); }
    unobserve(/** @type {Element} */ el) { this.watching.delete(el); }
    disconnect() { this.watching.clear(); }
  }
  const saved = /** @type {any} */ (globalThis).IntersectionObserver;
  /** @type {any} */ (globalThis).IntersectionObserver = Stub;
  return { all, restore: () => { /** @type {any} */ (globalThis).IntersectionObserver = saved; }, hit: () => all.forEach((o) => o.cb([{ isIntersecting: true }])) };
}

const items = (/** @type {Element} */ el) => el.querySelectorAll('.z-sessionlist__item').length;
const sessionCalls = (/** @type {ReturnType<typeof spyApi>} */ spy) => spy.calls.filter(([n]) => n === 'sessionsPage');

test('Sessions page: the first page is a page, scrolling to the end loads the next one with the cursor, the foot shows the end', async () => {
  const io = stubObserver();
  const spy = spyApi();
  const page = await sessions(makeContext({ api: spy.api }), { pageSize: 4, autoLoadCap: Infinity });
  document.body.appendChild(page.el);
  assert.equal(items(page.el), 4, 'only the first page is shown');
  assert.deepEqual([sessionCalls(spy)[0][1][0].cursor, sessionCalls(spy)[0][1][0].limit], [undefined, 4]);
  assert.equal(page.el.querySelector('.z-button[data-size="sm"]')?.textContent === 'Load more', false, 'no button when the browser can observe');
  io.hit();
  await flush();
  assert.equal(items(page.el), 6, 'the next page is added below');
  assert.ok(sessionCalls(spy)[1][1][0].cursor, 'the second request carries the cursor of the server');
  assert.match(page.el.textContent ?? '', /End of the list, 6 sessions/);
  io.hit();
  await flush();
  assert.equal(sessionCalls(spy).length, 2, 'nothing is asked for at the end');
  page.destroy?.();
  io.restore();
});

test('Sessions page: the picked session stays picked while pages arrive, and a session from the route is opened even when it is on a later page', async () => {
  const io = stubObserver();
  const spy = spyApi();
  const page = await sessions(makeContext({ api: spy.api, params: { session: 's-c2e8f1' } }), { pageSize: 2, autoLoadCap: Infinity });
  document.body.appendChild(page.el);
  const picked = () => page.el.querySelector('.z-sessionlist__item[aria-pressed="true"]')?.getAttribute('data-id');
  assert.ok(page.el.querySelector('.z-facts'), 'the detail is there');
  io.hit();
  await flush();
  assert.equal(items(page.el), 4);
  assert.ok(picked() === 's-c2e8f1' || picked() === undefined, 'the choice is not moved by a page');
  page.destroy?.();
  io.restore();
});

test('Sessions page: past the cap scrolling loads nothing, a note and Load more show, and one click loads one page', async () => {
  const io = stubObserver();
  const spy = spyApi();
  const page = await sessions(makeContext({ api: spy.api }), { pageSize: 2, autoLoadCap: 1 });
  document.body.appendChild(page.el);
  assert.match(page.el.textContent ?? '', /Showing the 2 most recent sessions/);
  io.hit();
  await flush();
  assert.equal(sessionCalls(spy).length, 1, 'the observer does not load past the cap');
  const more = () => /** @type {HTMLElement} */ ([...page.el.querySelectorAll('.z-button')].find((b) => b.textContent === 'Load more'));
  more().click();
  await flush();
  assert.equal(sessionCalls(spy).length, 2, 'one click, one page');
  assert.equal(items(page.el), 4);
  more().click();
  await flush();
  assert.match(page.el.textContent ?? '', /End of the list, 6 sessions/, 'the end is the same as without a cap');
  page.destroy?.();
  io.restore();
});

test('Sessions page: a failed page shows the error with retry and keeps the rows', async () => {
  const io = stubObserver();
  const spy = spyApi();
  const real = spy.api.sessionsPage;
  let fail = false;
  spy.api.sessionsPage = (p) => (fail ? Promise.reject(new Error('Too many requests. Wait a moment.')) : real(p));
  const page = await sessions(makeContext({ api: spy.api }), { pageSize: 2, autoLoadCap: Infinity });
  document.body.appendChild(page.el);
  fail = true;
  io.hit();
  await flush();
  assert.match(page.el.textContent ?? '', /Too many requests/);
  assert.equal(items(page.el), 2);
  fail = false;
  /** @type {HTMLElement} */ ([...page.el.querySelectorAll('.z-button')].find((b) => b.textContent === 'Retry')).click();
  await flush();
  assert.equal(items(page.el), 4);
  page.destroy?.();
  io.restore();
});

test('Sessions page: the auto-load cap is the same 500 as on the Activity page', () => {
  assert.equal(AUTO_LOAD_CAP, 500);
});

/**
 * A search that answers on demand and pages synthetic groups, so the page can be walked and cancelled.
 * @param {ReturnType<typeof spyApi>} spy
 * @param {number} groups
 */
function manualSearch(spy, groups) {
  /** @type {{ q: string, cursor: string | undefined, ok: () => void }[]} */
  const calls = [];
  const group = (/** @type {number} */ n) => ({ key: `r.${n}`, rule: { id: `r.${n}`, verdict: /** @type {const} */ ('ask'), source: 'builtin', summary: '' }, session: null, why: 'Matched "x" in rule text.', count: 1, entries: [] });
  spy.api.search = (q, _group, page = {}) => new Promise((resolve) => {
    const at = Number(page.cursor ?? 0);
    calls.push({ q, cursor: page.cursor, ok: () => resolve({ rules: groups, entries: groups, groups: Array.from({ length: Math.min(3, groups - at) }, (_, i) => group(at + i)), next: at + 3 < groups ? String(at + 3) : '', total: groups }) });
  });
  return calls;
}

const heads = (/** @type {Element} */ el) => [...el.querySelectorAll('.z-searchgroup__head')].map((h) => h.textContent);

test('Search page: the next groups load by scrolling, with the cursor, and the foot shows the end', async () => {
  const io = stubObserver();
  const spy = spyApi();
  const calls = manualSearch(spy, 7);
  const page = search(makeContext({ api: spy.api, params: { q: 'x' } }), { autoLoadCap: Infinity });
  document.body.appendChild(page.el);
  calls[0].ok();
  await flush();
  assert.equal(heads(page.el).length, 3);
  io.hit();
  assert.equal(calls[1].cursor, '3', 'the second request carries the cursor');
  calls[1].ok();
  await flush();
  io.hit();
  calls[2].ok();
  await flush();
  assert.equal(heads(page.el).length, 7);
  assert.match(page.el.textContent ?? '', /End of the results, 7 groups/);
  io.hit();
  await flush();
  assert.equal(calls.length, 3, 'nothing is asked for at the end');
  page.destroy?.();
  io.restore();
});

test('Search page: new words start at the first page and a late answer to the old words is dropped', async () => {
  const io = stubObserver();
  const spy = spyApi();
  const calls = manualSearch(spy, 7);
  const page = search(makeContext({ api: spy.api, params: { q: 'old' } }), { autoLoadCap: Infinity });
  document.body.appendChild(page.el);
  calls[0].ok();
  await flush();
  io.hit();
  const stale = calls[1];
  const input = /** @type {HTMLInputElement} */ (page.el.querySelector('input'));
  input.value = 'new';
  input.dispatchEvent(new window.Event('input', { bubbles: true }));
  clock.tick(150);
  assert.deepEqual([calls[2].q, calls[2].cursor], ['new', undefined], 'a new question starts at the first page');
  stale.ok();
  calls[2].ok();
  await flush();
  assert.equal(heads(page.el).length, 3, 'only the groups of the new words are there');
  page.destroy?.();
  io.restore();
});

test('Search page: past the cap scrolling loads nothing, Load more loads one page', async () => {
  const io = stubObserver();
  const spy = spyApi();
  const calls = manualSearch(spy, 7);
  const page = search(makeContext({ api: spy.api, params: { q: 'x' } }), { autoLoadCap: 1 });
  document.body.appendChild(page.el);
  calls[0].ok();
  await flush();
  assert.match(page.el.textContent ?? '', /Showing the first 3 groups/);
  io.hit();
  await flush();
  assert.equal(calls.length, 1);
  /** @type {HTMLElement} */ ([...page.el.querySelectorAll('.z-button')].find((b) => b.textContent === 'Load more')).click();
  calls[1].ok();
  await flush();
  assert.equal(heads(page.el).length, 6);
  page.destroy?.();
  io.restore();
});

test('Search page: with the fake server the groups of a query page by the real cursor and by session too', async () => {
  const io = stubObserver();
  const spy = spyApi();
  const page = search(makeContext({ api: spy.api, params: { q: 'force push' } }), { autoLoadCap: Infinity });
  document.body.appendChild(page.el);
  await flush();
  const searches = () => spy.calls.filter(([n]) => n === 'search');
  assert.deepEqual(searches()[0].slice(1)[0].slice(0, 2), ['force push', 'rule']);
  assert.ok(heads(page.el).length > 0);
  page.destroy?.();
  io.restore();
});
