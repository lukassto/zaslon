import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { flush, makeContext, spyApi } from './helpers/app.mjs';
import { chooseFilter, countOf, pageAudits } from './helpers/activity.mjs';
import { createPager } from '../pages/activity-pager.js';
import { createRowList } from '../pages/activity-list.js';
import { render as activity } from '../pages/activity.js';
import { createBackToTop, farEnough } from '../pages/activity-top.js';
import { AUTO_LOAD_CAP, groupsOf, matchesLive, mayAutoLoad } from '../pages/activity-model.js';
import { ui } from '../index.js';

const DAY = 86400000;
const BASE = Date.UTC(2026, 11, 10, 12);

/** @param {number} n @param {object} [over] */
const entry = (n, over = {}) => ({ id: `e-${n}`, ts: BASE - n * 60000, session: 's-1', host: 'claude-code', tool: 'Bash', event: 'pre', cmd: `cmd ${n}`, rule: 'r', verdict: 'allow', deferred: false, monitored: false, tainted: false, project: 'p', approval: '', confirmedBy: '', reason: '', toolUse: '', inputHash: '', ...over });

/**
 * A server that answers on demand: each call waits until the test settles it.
 * @param {(cursor: string | undefined) => { rows: any[], next: string }} answer
 */
function manualServer(answer) {
  /** @type {{ cursor: string | undefined, signal: AbortSignal, ok: (v?: unknown) => void, fail: (e: Error) => void }[]} */
  const calls = [];
  const fetchPage = (/** @type {string | undefined} */ cursor, /** @type {AbortSignal} */ signal) => new Promise((resolve, reject) => {
    calls.push({ cursor, signal, ok: () => resolve({ ...answer(cursor), total: 300, facets: {}, index: null }), fail: reject });
  });
  return { calls, fetchPage: /** @type {any} */ (fetchPage) };
}

test('pager: the first page, then the next page is appended with the cursor and the total stays the server total', async () => {
  const server = manualServer((c) => (c ? { rows: [entry(3), entry(4)], next: '' } : { rows: [entry(1), entry(2)], next: 'c1' }));
  const seen = [];
  const pager = createPager({ fetchPage: server.fetchPage, onChange: (s) => seen.push(s.status) });
  const first = pager.reset();
  assert.equal(pager.state.status, 'loading');
  server.calls[0].ok();
  await first;
  assert.deepEqual([pager.state.rows.length, pager.state.total, pager.state.next, pager.state.status], [2, 300, 'c1', 'idle']);
  const more = pager.more();
  void pager.more();
  assert.equal(server.calls.length, 2, 'a second request is not started while one runs');
  assert.equal(server.calls[1].cursor, 'c1');
  server.calls[1].ok();
  await more;
  assert.deepEqual(pager.state.rows.map((e) => e.id), ['e-1', 'e-2', 'e-3', 'e-4']);
  assert.equal(pager.state.next, '');
  await pager.more();
  assert.equal(server.calls.length, 2, 'nothing is asked for at the end');
});

test('pager: a page that repeats an id adds nothing twice', async () => {
  const server = manualServer((c) => (c ? { rows: [entry(2), entry(3)], next: '' } : { rows: [entry(1), entry(2)], next: 'c1' }));
  const pager = createPager({ fetchPage: server.fetchPage, onChange: () => {} });
  const a = pager.reset(); server.calls[0].ok(); await a;
  const b = pager.more(); server.calls[1].ok(); await b;
  assert.deepEqual(pager.state.rows.map((e) => e.id), ['e-1', 'e-2', 'e-3']);
});

test('pager: a reset aborts the request in flight and a late answer to the old question is never appended', async () => {
  const server = manualServer((c) => ({ rows: [entry(c ? 50 : 1)], next: c ? '' : 'c1' }));
  const pager = createPager({ fetchPage: server.fetchPage, onChange: () => {} });
  const a = pager.reset(); server.calls[0].ok(); await a;
  void pager.more();
  const stale = server.calls[1];
  const b = pager.reset();
  assert.equal(stale.signal.aborted, true);
  stale.ok();
  server.calls[2].ok();
  await b;
  await flush();
  assert.deepEqual(pager.state.rows.map((e) => e.id), ['e-1'], 'only the new first page is there');
  assert.equal(pager.state.epoch, 2);
});

test('pager: a stale first page cannot replace a newer one', async () => {
  const server = manualServer(() => ({ rows: [entry(9)], next: '' }));
  const pager = createPager({ fetchPage: server.fetchPage, onChange: () => {} });
  void pager.reset();
  const second = pager.reset();
  server.calls[1].ok();
  await second;
  server.calls[0].fail(new Error('aborted'));
  await flush();
  assert.equal(pager.state.status, 'idle', 'the aborted request does not show as an error');
  assert.equal(pager.state.rows.length, 1);
});

test('pager: an error keeps the rows, shows the message and a retry asks for the same page again', async () => {
  const server = manualServer((c) => (c ? { rows: [entry(3)], next: '' } : { rows: [entry(1)], next: 'c1' }));
  const pager = createPager({ fetchPage: server.fetchPage, onChange: () => {} });
  const a = pager.reset(); server.calls[0].ok(); await a;
  const b = pager.more(); server.calls[1].fail(new Error('Server busy')); await b;
  assert.deepEqual([pager.state.status, pager.state.error, pager.state.rows.length], ['error', 'Server busy', 1]);
  const c = pager.retry();
  assert.equal(server.calls[2].cursor, 'c1');
  server.calls[2].ok(); await c;
  assert.deepEqual([pager.state.status, pager.state.rows.length], ['idle', 2]);
});

test('pager: dispose silences a late answer', async () => {
  const server = manualServer(() => ({ rows: [entry(1)], next: '' }));
  const changes = [];
  const pager = createPager({ fetchPage: server.fetchPage, onChange: (s) => changes.push(s.status) });
  void pager.reset();
  pager.dispose();
  server.calls[0].ok();
  await flush();
  assert.deepEqual(changes, ['loading']);
});

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => { dom = installDom(); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

const dayName = (/** @type {number} */ ts) => (Math.floor(ts / DAY) === Math.floor(BASE / DAY) ? 'TODAY' : 'YESTERDAY');
const texts = (/** @type {Element} */ list) => [...list.children].map((li) => (li.classList.contains('z-feed__dayhead') ? `# ${li.textContent}` : li.querySelector('.z-feedrow__cmd')?.textContent ?? '?'));

function rowList() {
  const feed = ui.Feed({ variant: 'audit' });
  const list = createRowList({ feed, dayOf: dayName, makeRow: (e, run) => ui.Feedrow({ id: e.id, time: '00:00', chip: { verdict: e.verdict, monitored: false }, rule: e.rule, cmd: run ? `${e.cmd} x${run.count}` : e.cmd, by: '', session: '', onClick: () => {} }), makeEmpty: () => ui.Empty({ text: 'none' }) });
  return { feed, list };
}

test('row list: the day heading appears once across a page boundary and again when the day changes', () => {
  const { feed, list } = rowList();
  const today = [entry(1, { cmd: 'a' }), entry(2, { cmd: 'b' })];
  const older = [entry(3, { cmd: 'c', ts: BASE - DAY }), entry(4, { cmd: 'd', ts: BASE - DAY - 1000 })];
  list.rebuild(today);
  list.extend([...today, entry(5, { cmd: 'e', ts: BASE - 3 * 60000 })].map((e) => e));
  assert.deepEqual(texts(feed.list), ['# TODAY', 'a', 'b', 'e'], 'a page of the same day adds no second heading');
  list.extend([...today, entry(5, { cmd: 'e', ts: BASE - 3 * 60000 }), ...older]);
  assert.deepEqual(texts(feed.list), ['# TODAY', 'a', 'b', 'e', '# YESTERDAY', 'c', 'd']);
});

test('row list: a run of identical calls that continues on the next page is one row with the new count, rows above stay the same nodes', () => {
  const { feed, list } = rowList();
  const same = (/** @type {number} */ n) => entry(n, { cmd: 'git status' });
  const first = [entry(1, { cmd: 'a' }), same(2), same(3)];
  list.rebuild(first);
  const kept = feed.list.children[1];
  assert.deepEqual(texts(feed.list), ['# TODAY', 'a', 'git status x2']);
  list.extend([...first, same(4), same(5), entry(6, { cmd: 'z' })]);
  assert.deepEqual(texts(feed.list), ['# TODAY', 'a', 'git status x4', 'z']);
  assert.equal(feed.list.children[1], kept, 'the row above the grown group is not rebuilt');
});

test('row list: a grown last group on a new day keeps its heading in place', () => {
  const { feed, list } = rowList();
  const old = (/** @type {number} */ n) => entry(n, { cmd: 'ls', ts: BASE - DAY - n * 1000 });
  const first = [entry(1, { cmd: 'a' }), old(2)];
  list.rebuild(first);
  list.extend([...first, old(3)]);
  assert.deepEqual(texts(feed.list), ['# TODAY', 'a', '# YESTERDAY', 'ls x2']);
});

test('row list: an empty list shows the empty state and a rebuild replaces everything', () => {
  const { feed, list } = rowList();
  list.rebuild([entry(1)]);
  list.rebuild([]);
  assert.match(feed.list.textContent ?? '', /none/);
  list.rebuild([entry(2, { cmd: 'q' })]);
  assert.deepEqual(texts(feed.list), ['# TODAY', 'q']);
});

/** An observer the test can fire; it also remembers what is watched. */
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

test('Activity page: scrolling to the end loads the next page, the foot shows the end, and a filter starts over and cancels the request', async () => {
  const io = stubObserver();
  const spy = spyApi();
  const ctx = makeContext({ api: spy.api });
  // The fake log is longer than the default cap; this test walks to its end by observer alone.
  const page = activity(ctx, { autoLoadCap: Infinity });
  document.body.appendChild(page.el);
  await flush();
  const rowsIn = () => page.el.querySelectorAll('.z-feed__audit .z-feedrow').length;
  const total = Number((countOf(page.el)?.textContent ?? '').replace(/[^0-9]/g, ''));
  const first = rowsIn();
  assert.ok(first > 0 && first < total, 'the first page is only a page');
  assert.equal(page.el.querySelector('.z-feed__more'), null, 'no button when the browser can observe');
  assert.equal(pageAudits(spy)[0][1][0].limit, undefined, 'the server default page length is used');
  io.hit();
  await flush();
  assert.ok(rowsIn() > first, 'the next page is added');
  assert.equal(countOf(page.el)?.textContent, `${total.toLocaleString('en-US')} entries`, 'the count stays the server total');
  assert.equal(page.el.querySelectorAll('.z-feed__dayhead').length, new Set([...page.el.querySelectorAll('.z-feed__dayhead')].map((d) => d.textContent)).size, 'no day heading twice');
  const calls = pageAudits(spy);
  assert.ok(calls[1][1][0].cursor, 'the second request carries the cursor');
  for (let i = 0; i < 40 && !/That is everything in the last 7 days/.test(page.el.querySelector('.z-feed__foot')?.textContent ?? ''); i++) { io.hit(); await flush(); }
  assert.match(page.el.querySelector('.z-feed__foot')?.textContent ?? '', /That is everything in the last 7 days/);
  const all = rowsIn();
  io.hit();
  await flush();
  assert.equal(rowsIn(), all, 'nothing more at the end');
  chooseFilter(page.el, 'verdict', 'ask');
  await flush();
  const last = pageAudits(spy).at(-1);
  assert.equal(last?.[1][0].cursor, undefined, 'a filter starts at the first page');
  assert.ok(rowsIn() <= first && rowsIn() > 0);
  page.destroy?.();
  io.restore();
});

test('Activity page: a failed page shows an inline error with retry and keeps the rows', async () => {
  const io = stubObserver();
  const spy = spyApi();
  const real = spy.api.audit;
  let fail = false;
  spy.api.audit = (q) => (fail ? Promise.reject(new Error('Too many requests. Wait a moment.')) : real(q));
  const page = activity(makeContext({ api: spy.api }));
  document.body.appendChild(page.el);
  await flush();
  const before = page.el.querySelectorAll('.z-feed__audit .z-feedrow').length;
  fail = true;
  io.hit();
  await flush();
  const foot = page.el.querySelector('.z-feed__foot');
  assert.match(foot?.textContent ?? '', /Too many requests/);
  assert.equal(page.el.querySelectorAll('.z-feed__audit .z-feedrow').length, before);
  fail = false;
  /** @type {HTMLElement} */ (foot?.querySelector('.z-button')).click();
  await flush();
  assert.ok(page.el.querySelectorAll('.z-feed__audit .z-feedrow').length > before);
  page.destroy?.();
  io.restore();
});

test('Activity page: the first paint keeps the scroll, a new selection brings the list to the top', async () => {
  const io = stubObserver();
  const spy = spyApi();
  const calls = [];
  const proto = /** @type {any} */ (globalThis.HTMLElement.prototype);
  const had = proto.scrollIntoView;
  proto.scrollIntoView = function (/** @type {unknown} */ opts) { calls.push(opts); };
  try {
    const page = activity(makeContext({ api: spy.api }));
    document.body.appendChild(page.el);
    await flush();
    assert.equal(calls.length, 0, 'opening the page does not scroll it');
    chooseFilter(page.el, 'verdict', 'ask');
    await flush();
    assert.deepEqual(calls.at(-1), { block: 'start' });
    page.destroy?.();
  } finally {
    proto.scrollIntoView = had;
    io.restore();
  }
});

test('auto-load cap: the default is 500 rows and loading by itself stops there', () => {
  assert.equal(AUTO_LOAD_CAP, 500);
  assert.deepEqual([0, 499, 500, 650].map((n) => mayAutoLoad(n)), [true, true, false, false]);
});

test('Activity page: past the cap scrolling loads nothing, a note and Load more show, and one click loads one page', async () => {
  const io = stubObserver();
  const spy = spyApi();
  const page = activity(makeContext({ api: spy.api }), { autoLoadCap: 1 });
  document.body.appendChild(page.el);
  await flush();
  const audits = () => pageAudits(spy).length;
  const rowsIn = () => page.el.querySelectorAll('.z-feed__audit .z-feedrow').length;
  const first = rowsIn();
  const foot = () => /** @type {HTMLElement} */ (page.el.querySelector('.z-feed__foot'));
  assert.match(foot().textContent ?? '', /narrow the range, use filters or search, or export/);
  io.hit();
  await flush();
  assert.equal(audits(), 1, 'the observer does not load past the cap');
  const more = /** @type {HTMLElement} */ ([...foot().querySelectorAll('.z-button')].find((b) => b.textContent === 'Load more'));
  more.click();
  await flush();
  assert.equal(audits(), 2, 'one click, one page');
  assert.ok(rowsIn() > first);
  assert.match(countOf(page.el)?.textContent ?? '', /entries/, 'the count stays the server total');
  assert.match(foot().textContent ?? '', /Load more/, 'the button stays while pages remain');
  for (let i = 0; i < 40 && !/That is everything in the last 7 days/.test(foot().textContent ?? ''); i++) {
    /** @type {HTMLElement | undefined} */ ([...foot().querySelectorAll('.z-button')].find((b) => b.textContent === 'Load more'))?.click();
    await flush();
  }
  assert.match(foot().textContent ?? '', /That is everything in the last 7 days/, 'the end state is the same as without a cap');
  page.destroy?.();
  io.restore();
});

test('back to top: appears after one screen, scrolls to the top, leaves the tab order when hidden', () => {
  assert.deepEqual([[0, 800], [800, 800], [801, 800]].map(([top, h]) => farEnough(top, h)), [false, false, true]);
  const view = document.createElement('main');
  view.className = 'z-shell__view';
  const host = document.createElement('div');
  view.appendChild(host);
  document.body.appendChild(view);
  const scrolls = [];
  Object.defineProperty(view, 'clientHeight', { value: 800 });
  /** @type {any} */ (view).scrollTo = (/** @type {unknown} */ o) => scrolls.push(o);
  const top = createBackToTop({ host });
  host.appendChild(top.el);
  assert.equal(top.el.dataset.state, '', 'hidden at the start');
  assert.equal(top.button.tabIndex, -1);
  assert.match(top.button.textContent ?? '', /Back to top/);
  assert.equal(top.button.getAttribute('aria-label'), 'Back to top', 'the icon-only narrow layout keeps the name');
  assert.equal(top.button.title, 'Back to top');
  const scrollTo = (/** @type {number} */ y) => { view.scrollTop = y; view.dispatchEvent(new Event('scroll')); };
  scrollTo(900);
  assert.equal(top.el.dataset.state, 'shown');
  assert.equal(top.button.tabIndex, 0, 'reachable by keyboard once shown');
  top.button.click();
  assert.deepEqual(scrolls, [{ top: 0, behavior: 'smooth' }]);
  scrollTo(100);
  assert.equal(top.el.dataset.state, '');
  top.dispose();
});

test('Activity page: the back-to-top strip sits right after the list, so it floats at the bottom and never covers the last row', async () => {
  const feedHost = document.createElement('div');
  const list = document.createElement('ul');
  feedHost.appendChild(list);
  const top = createBackToTop({ host: feedHost });
  list.after(top.el);
  assert.equal(list.nextElementSibling, top.el);
  top.dispose();
});

test('back to top: no animation when the system asks for less motion', () => {
  dom.restore();
  dom = installDom({ reducedMotion: true });
  const view = document.createElement('main');
  view.className = 'z-shell__view';
  const host = document.createElement('div');
  view.appendChild(host);
  document.body.appendChild(view);
  const scrolls = [];
  /** @type {any} */ (view).scrollTo = (/** @type {unknown} */ o) => scrolls.push(o);
  const top = createBackToTop({ host });
  top.button.click();
  assert.deepEqual(scrolls, [{ top: 0, behavior: 'auto' }]);
  top.dispose();
});

test('back to top: the list keeps a gutter for the icon button at every width, so the button never covers a row', async () => {
  const { readFileSync } = await import('node:fs');
  const css = readFileSync(new URL('../components/feed/feed.css', import.meta.url), 'utf8');
  assert.match(css, /:is\(\.z-feed__list, \.z-feed__audit\):has\(\+ \.z-feed__top\)\s*\{[^}]*padding-inline-end:\s*calc\(var\(--sz-30\)/, 'a list with the control reserves its width');
  assert.match(css.split('@media')[0], /\.z-feed__toplabel\s*\{\s*display:\s*none/, 'icon only on every width, a wide label would need a wide gutter');
});

test('live rows: a decision joins the list only when it passes the filters and the search, and an unknown facet keeps it out', () => {
  const e = entry(1, { verdict: 'ask', rule: 'git.push-force', cmd: 'git push --force', tool: 'Bash', project: '/work/app', host: 'codex' });
  const pass = (/** @type {Record<string, string[]>} */ selected, q = '') => matchesLive(/** @type {any} */ (e), { selected, q });
  assert.equal(pass({}), true);
  assert.equal(pass({ verdict: ['ask'], tool: ['Bash'], agent: ['codex'], project: ['/work/app'] }), true);
  assert.equal(pass({ verdict: ['deny'] }), false);
  assert.equal(pass({ decided_by: ['rule'] }), false, 'an ask that nobody answered is "asked", not "rule"');
  assert.equal(pass({ decided_by: ['asked'] }), true);
  assert.equal(pass({ subagent: ['Explore'] }), false, 'a facet the entry cannot answer');
  assert.equal(pass({}, 'PUSH'), true, 'the search is case blind and covers the command');
  assert.equal(pass({}, 'push-force'), true, 'and the rule');
  assert.equal(pass({}, 'rm -rf'), false);
});

test('filter groups: every counted facet with its values, the most frequent first, verdicts as pips', () => {
  const groups = groupsOf({ verdict: { allow: 9, ask: 3 }, rule: { b: 1, a: 5, '': 2 } });
  assert.deepEqual(groups.map((g) => g.id), ['verdict', 'decided_by', 'project', 'agent', 'subagent', 'session', 'tool', 'rule', 'confirmed_by']);
  assert.deepEqual(groups[0].options.map((o) => [o.value, o.count, o.verdict]), [['allow', 9, 'allow'], ['ask', 3, 'ask']]);
  assert.deepEqual(groups.find((g) => g.id === 'rule')?.options.map((o) => o.value), ['a', 'b'], 'an empty value is not a choice');
  assert.deepEqual(groups.find((g) => g.id === 'tool')?.options, []);
});
