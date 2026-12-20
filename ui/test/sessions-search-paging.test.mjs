import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { flush, makeContext, spyApi } from './helpers/app.mjs';
import { render as sessions } from '../pages/sessions.js';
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

test('Sessions page: a row opens the page of its session, and an address with a session shows that page whatever page of the list it would be on', async () => {
  const io = stubObserver();
  const spy = spyApi();
  const ctx = makeContext({ api: spy.api });
  const page = await sessions(ctx, { pageSize: 2, autoLoadCap: Infinity });
  document.body.appendChild(page.el);
  assert.equal(page.el.querySelector('.z-facts'), null, 'the list page has no detail beside it');
  const row = /** @type {HTMLElement} */ (page.el.querySelectorAll('.z-sessionlist__item')[1]);
  row.click();
  assert.deepEqual(ctx.went.at(-1), ['sessions', { session: row.dataset.id }]);
  page.destroy?.();
  const detail = await sessions(makeContext({ api: spy.api, params: { session: 's-c2e8f1' } }), { pageSize: 2, autoLoadCap: Infinity });
  document.body.appendChild(detail.el);
  assert.ok(detail.el.querySelector('.z-facts'), 'the page of the session');
  assert.equal(detail.el.querySelector('.z-sessionlist'), null, 'and no list');
  assert.equal(sessionCalls(spy).length, 1, 'the session page does not page the list');
  await flush();
  detail.destroy?.();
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

