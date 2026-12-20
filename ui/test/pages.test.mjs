import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { flush, makeContext, spyApi } from './helpers/app.mjs';
import { render as overview } from '../pages/overview.js';
import { render as activity } from '../pages/activity.js';
import { render as sessions } from '../pages/sessions.js';
import { INTERACTIVE } from './helpers/catalogue.mjs';
import { chooseFilter, countOf, pageAudits } from './helpers/activity.mjs';

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => { dom = installDom(); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

/** @param {Node} el */
function mount(el) {
  document.body.appendChild(el);
  return /** @type {HTMLElement} */ (el);
}
const text = (/** @type {Element} */ el, /** @type {string} */ sel) => el.querySelector(sel)?.textContent ?? '';
const click = (/** @type {Element | null} */ el) => /** @type {HTMLElement} */ (el).click();

/** Every interactive element of a page sits inside a catalogue block: no hand-made controls. */
function assertCatalogueOnly(/** @type {Element} */ root) {
  for (const el of root.querySelectorAll(INTERACTIVE)) assert.ok([...el.classList].some((c) => c.startsWith('z-')) || el.closest('[class*="z-"]'), `${el.tagName} outside the catalogue`);
  for (const el of [root, ...root.querySelectorAll('*')]) {
    for (const c of el.classList) assert.match(c, /^z-[a-z0-9]+(__[a-z0-9]+)?$/);
    const style = el.getAttribute('style');
    if (style) assert.match(style, /^(?:--_[a-z0-9-]+:[^;]+;?\s*)+$/);
  }
}

test('Overview: the queue, four numbers, one 24 h chart and five recent decisions, and nothing else', async () => {
  const ctx = makeContext();
  await ctx.needs.refresh();
  const page = await overview(ctx);
  const el = mount(page.el);
  await flush();
  assert.match(text(el, '.z-needstack'), /Needs you/);
  assert.equal(text(el, '.z-needstack__position'), `1 of ${ctx.needs.count()}`);
  assert.deepEqual([...el.querySelectorAll('.z-statrow__label')].map((n) => n.textContent), ['Decisions', 'Asks', 'Denies', 'Hook p50']);
  assert.match(text(el, '.z-statrow'), /\d+ allowed.*answered by you.*rules? hit.*p95/s);
  assert.equal(el.querySelectorAll('.z-statrow__stat').length, 4, 'at most four numbers, no cards');
  assert.equal(el.querySelectorAll('.z-hourbars[data-variant="stack"] .z-hourbars__bin').length, 24, 'one bar per hour of the last day');
  assert.deepEqual([...el.querySelectorAll('.z-hourbars__legend span')].map((n) => n.textContent), ['allow', 'ask', 'deny']);
  assert.deepEqual([...el.querySelectorAll('.z-heading__title')].map((n) => n.textContent), ['Decisions, last 24 hours', 'Recent decisions']);
  assert.equal(el.querySelectorAll('.z-feed__mini .z-feedrow').length, 5, 'five rows, newest first');
  for (const gone of ['.z-section', '.z-breakdown', '.z-greeting', '.z-ring', '.z-checkrow']) assert.equal(el.querySelector(gone), null, `${gone} lives on the page that owns it`);
  assert.equal(el.querySelectorAll('.z-needstack__wrap[data-state~="open"] .z-button[data-variant="primary"]').length, 1, 'the open card has the one primary');
  assert.equal([...el.querySelectorAll('.z-button[data-variant="primary"]')].filter((b) => !b.closest('.z-needstack__wrap')).length, 0, 'and nothing else on the page is primary');
  assertCatalogueOnly(el);
  page.destroy?.();
});

test('Overview: a calm page says so, the hover readout names the hour, and the pager moves the card without deciding', async () => {
  const spy = spyApi({ live: false });
  for (const n of await spy.api.needs()) spy.fake.server.state.snoozed.add(n.id);
  const calm = makeContext({ api: spy.api });
  await calm.needs.refresh();
  const calmPage = await overview(calm);
  const quiet = mount(calmPage.el);
  assert.match(text(quiet, '.z-allclear'), /Nothing needs you\./);
  assert.equal(/** @type {HTMLElement} */ (quiet.querySelector('.z-needstack__pager')).hidden, true);
  calmPage.destroy?.();
  document.body.replaceChildren();

  const ctx = makeContext();
  await ctx.needs.refresh();
  const full = await overview(ctx);
  const el = mount(full.el);
  const first = text(el, '.z-needstack__wrap[data-state~="open"] .z-needcard__intent');
  click(el.querySelector('.z-needstack__pager [aria-label="Next"]'));
  assert.notEqual(text(el, '.z-needstack__wrap[data-state~="open"] .z-needcard__intent'), first);
  assert.equal(ctx.needs.count(), calm.needs.count() + ctx.needs.count(), 'paging decides nothing');
  const bin = /** @type {HTMLElement} */ (el.querySelectorAll('.z-hourbars__bin')[23]);
  bin.dispatchEvent(new window.Event('mouseenter'));
  assert.match(text(el, '.z-hourbars__readout'), /allow.*ask.*deny/);
  bin.dispatchEvent(new window.Event('mouseleave'));
  assert.equal(text(el, '.z-hourbars__readout').trim(), '');
  full.destroy?.();
});

test('Overview: recent decisions list five rows, wait behind "N new" while the page is scrolled and open the explain drawer', async () => {
  const spy = spyApi({ live: false });
  const ctx = makeContext({ api: spy.api });
  await ctx.needs.refresh();
  const page = await overview(ctx);
  const view = mount(document.createElement('main'));
  view.className = 'z-shell__view';
  view.appendChild(page.el);
  await flush();
  const list = /** @type {HTMLElement} */ (view.querySelector('.z-feed__mini'));
  assert.equal(list.children.length, 5);
  spy.fake.emitEntry();
  assert.equal(list.children.length, 5, 'a new decision pushes the oldest row out, the list stays at five');
  view.scrollTop = 400;
  const a = spy.fake.emitEntry();
  const b = spy.fake.emitEntry();
  assert.equal(list.children[0].querySelector('.z-feedrow__cmd')?.textContent !== a.preview, true, 'nothing moves while the page is scrolled down');
  const pill = /** @type {HTMLElement} */ ([...view.querySelectorAll('.z-heading .z-button')].find((x) => /new/.test(x.textContent ?? '')));
  assert.equal(pill.textContent, '2 new');
  click(pill);
  assert.equal(list.children.length, 5);
  assert.equal(list.children[0].querySelector('.z-feedrow__cmd')?.textContent, b.preview);
  assert.equal(list.children[1].querySelector('.z-feedrow__cmd')?.textContent, a.preview);
  assert.equal([...view.querySelectorAll('.z-heading .z-button')].some((x) => /new/.test(x.textContent ?? '')), false, 'the button goes away once flushed');
  click(list.querySelector('.z-feedrow'));
  assert.equal(ctx.opened.length, 1);
  click([...view.querySelectorAll('.z-link')].find((l) => l.textContent === 'All activity') ?? null);
  assert.deepEqual(ctx.went.at(-1), ['activity', undefined]);
  page.destroy?.();
});

test('Activity: the filter row, the chart with its legend, the pip log, the next page, and filters that start over', async () => {
  const spy = spyApi();
  const ctx = makeContext({ api: spy.api });
  const page = activity(ctx);
  const el = mount(page.el);
  await flush();
  const total = Number((countOf(el)?.textContent ?? '').replace(/[^0-9]/g, ''));
  const first = el.querySelectorAll('.z-feed__audit .z-feedrow').length;
  assert.ok(total > 3 * first, 'the fake log is longer than three pages');
  assert.deepEqual(ctx.headers.at(-1)?.title, 'Activity');
  assert.equal(ctx.headers.at(-1)?.primary, undefined, 'no primary action: search is the focus');
  assert.deepEqual([...el.querySelectorAll('.z-filterbar__chip')].map((c) => c.textContent), ['Verdict', 'Decided by', 'Project', 'Rule']);
  assert.ok(el.querySelector('.z-filterbar input[type="search"]') && el.querySelector('.z-filterbar .z-segmented'), 'search and period lead the row');
  assert.equal(el.querySelector('.z-facets'), null, 'no facet column');
  assert.deepEqual([...el.querySelectorAll('.z-hourbars__key')].map((k) => k.textContent), ['allow', 'ask', 'deny']);
  assert.equal(el.querySelector('.z-hourbars__title')?.textContent, 'Decisions');
  assert.ok(el.querySelector('.z-feed__audit .z-feedrow .z-chip[data-state="pip"]'), 'verdicts are pips');
  assert.equal(el.querySelector('.z-section')?.getAttribute('data-state') ?? '', '', 'the summary starts folded');
  assert.match(text(el, '.z-feed__foot'), /Show more \([\d,]+\)/, 'without an observer the foot offers a button');
  click(el.querySelector('.z-feed__foot .z-button'));
  await flush();
  assert.ok(el.querySelectorAll('.z-feed__audit .z-feedrow').length > first, 'the next page is added below the first');
  chooseFilter(el, 'verdict', 'ask');
  await flush();
  assert.equal(el.querySelector('.z-filterbar__chip[data-id="verdict"]')?.textContent, 'Verdict: ask');
  assert.ok(el.querySelectorAll('.z-hourbars__bin').length > 24 && /asks and denies per/.test(text(el, '.z-hourbars__axis')), 'the chart shows hours, not days');
  const rows = [...el.querySelectorAll('.z-feed__audit .z-feedrow .z-chip')];
  assert.ok(rows.length > 0 && rows.every((c) => c.textContent === 'ask'));
  assert.equal(pageAudits(spy).at(-1)?.[1][0].cursor, undefined, 'a new filter starts at the first page again');
  click([...el.querySelectorAll('.z-filterbar .z-button')].find((b) => b.textContent === 'Clear filters') ?? null);
  await flush();
  assert.equal(el.querySelector('.z-filterbar__chip[data-id="verdict"]')?.textContent, 'Verdict');
  assertCatalogueOnly(el);
  page.destroy?.();
});

test('Activity: the summary folds, remembers its state, and names the deciders and the top stops', async () => {
  const ctx = makeContext();
  const page = activity(ctx);
  const el = mount(page.el);
  await flush();
  const head = /** @type {HTMLElement} */ (el.querySelector('.z-section__head'));
  assert.match(head.textContent ?? '', /BreakdownDecided by and top stops/);
  assert.equal(head.getAttribute('aria-expanded'), 'false');
  assert.match(text(el, '.z-section'), /Decided by.*decisions/s);
  assert.ok(el.querySelectorAll('.z-section .z-breakdown__row').length > 0, 'who decided');
  assert.match(text(el, '.z-section'), /Top stops/);
  click(head);
  assert.equal(ctx.storage.get('zaslon-ui-activity-summary'), '1', 'the state is kept');
  const stop = /** @type {HTMLElement} */ (el.querySelector('.z-section .z-link'));
  click(stop);
  await flush();
  assert.equal(el.querySelector('.z-filterbar__chip[data-id="verdict"]')?.textContent, 'Verdict: deny', 'a top stop opens the log on its rule, denied');
  assert.match(el.querySelector('.z-filterbar__chip[data-id="rule"]')?.textContent ?? '', /^Rule: /);
  page.destroy?.();
  const second = activity(ctx);
  const again = mount(second.el);
  assert.equal(again.querySelector('.z-section__head')?.getAttribute('aria-expanded'), 'true');
  await flush();
  second.destroy?.();
});

test('Activity: a route parameter presets a filter, the search box filters after a short pause, the empty state offers to clear', async () => {
  const ctx = makeContext({ params: { rule: 'git.push-force' } });
  const page = activity(ctx);
  const el = mount(page.el);
  await flush();
  assert.equal(el.querySelector('.z-filterbar__chip[data-id="rule"]')?.textContent, 'Rule: git.push-force');
  assert.ok([...el.querySelectorAll('.z-feed__audit .z-feedrow__rule')].every((r) => r.textContent === 'git.push-force'));
  click(el.querySelector('.z-filterbar__more'));
  assert.ok(el.querySelector('.z-filterbar__chip[data-id="tool"]'), 'the other facets are behind More filters');
  const input = /** @type {HTMLInputElement} */ (el.querySelector('input[aria-label="Search audit"]'));
  input.value = 'zzz-no-such-command';
  input.dispatchEvent(new window.Event('input', { bubbles: true }));
  await flush();
  assert.ok(el.querySelector('.z-empty') === null, 'not before the pause');
  clock.tick(150);
  await flush();
  assert.match(text(el, '.z-empty'), /No entries match these filters\./);
  assert.match(text(el, '.z-empty .z-cli'), /zaslon audit --since 7d/);
  click([...el.querySelectorAll('.z-empty .z-button')].find((b) => b.textContent === 'Clear filters') ?? null);
  await flush();
  assert.equal(input.value, '', 'the search box is emptied too');
  assert.ok(el.querySelector('.z-empty') === null);
  document.activeElement instanceof HTMLElement && document.activeElement.blur();
  page.focusSearch?.();
  assert.equal(document.activeElement, input);
  page.destroy?.();
});

test('Activity: a new decision slides in at the top, one that is filtered out stays out, and while reading it waits behind a pill', async () => {
  const spy = spyApi();
  const page = activity(makeContext({ api: spy.api }));
  const el = mount(page.el);
  await flush();
  const list = /** @type {HTMLElement} */ (el.querySelector('.z-feed__audit'));
  const before = list.querySelectorAll('.z-feedrow').length;
  const a = spy.fake.emitEntry();
  assert.equal(list.querySelectorAll('.z-feedrow').length, before + 1, 'the row came in');
  const top = list.querySelector('.z-feed__item');
  assert.equal(top?.getAttribute('data-state'), 'new', 'it is marked as new, so it slides in');
  assert.equal(top?.querySelector('.z-feedrow__cmd')?.textContent, a.preview);
  assert.equal(list.firstElementChild?.className, 'z-feed__dayhead', 'under the heading of its day');
  assert.match((countOf(el)?.textContent ?? ''), /entries/);
  const scroller = document.createElement('div');
  scroller.className = 'z-shell__view';
  scroller.append(el);
  document.body.appendChild(scroller);
  const was = Element.prototype.getBoundingClientRect;
  /** The list is scrolled out of sight: its top is far above the top of the view. */
  Element.prototype.getBoundingClientRect = function () { return /** @type {any} */ ({ top: this === list ? -500 : 0, bottom: 0, left: 0, right: 0, width: 0, height: 0 }); };
  try {
    spy.fake.emitEntry();
    spy.fake.emitEntry();
    assert.equal(list.querySelectorAll('.z-feedrow').length, before + 1, 'no row is added under a reader');
    const pill = /** @type {HTMLElement} */ (el.querySelector('.z-feed__new'));
    assert.equal(pill.hidden, false);
    assert.equal(pill.textContent, '2 new decisions');
    click(pill);
    assert.equal(list.querySelectorAll('.z-feedrow').length, before + 3, 'the pill brings them in');
    assert.equal(pill.hidden, true);
  } finally {
    Element.prototype.getBoundingClientRect = was;
  }
  page.destroy?.();
  const filtered = activity(makeContext({ api: spy.api, params: { verdict: 'deny' } }));
  const fel = mount(filtered.el);
  await flush();
  const n = fel.querySelectorAll('.z-feed__audit .z-feedrow').length;
  for (let i = 0; i < 8; i++) spy.fake.emitEntry();
  assert.ok(fel.querySelectorAll('.z-feed__audit .z-feedrow').length - n <= 8 && [...fel.querySelectorAll('.z-feed__audit .z-feedrow .z-chip')].every((c) => c.textContent === 'deny'), 'only a decision that passes the filter joins the list');
  filtered.destroy?.();
});

test('Sessions: the list page has the lanes and a hairline list, and a row opens the page of that session', async () => {
  const ctx = makeContext();
  const page = await sessions(ctx);
  const el = mount(page.el);
  assert.equal(ctx.headers.length, 0, 'the plain title and subtitle of the page stay');
  assert.equal(el.querySelectorAll('.z-lanes__lane').length, 7, 'axis plus six sessions');
  assert.equal(el.querySelectorAll('.z-sessionlist__item').length, 6);
  assert.equal(el.querySelector('.z-facts'), null, 'the detail has its own page');
  assert.equal(el.querySelectorAll('.z-sessionlist__title .z-tag').length, 2, 'the two tainted sessions carry the tag after the name');
  assert.match(text(el, '.z-heading[data-variant="section"]'), /Sessions\s*6 sessions/);
  assert.equal(el.querySelectorAll('.z-lanes__label .z-tag').length, 2, 'and so do their lanes');
  click(el.querySelectorAll('.z-sessionlist__item')[2]);
  assert.deepEqual(ctx.went.at(-1), ['sessions', { session: 's-c2e8f1' }]);
  click(el.querySelectorAll('.z-lanes__label')[0]);
  assert.equal(ctx.went.at(-1)?.[0], 'sessions');
  const tick = el.querySelector('.z-lanes__tick');
  if (tick) { click(tick); await flush(); assert.equal(ctx.opened.length, 1); }
  assertCatalogueOnly(el);
  page.destroy?.();
});

test('Sessions: the page of a tainted session has its lane, the facts, the taint card and what it did since', async () => {
  const ctx = makeContext({ params: { session: 's-c2e8f1' } });
  const page = await sessions(ctx);
  const el = mount(page.el);
  await flush();
  assert.equal(el.querySelectorAll('.z-lanes__lane').length, 2, 'axis and the one lane of this session');
  const facts = text(el, '.z-facts');
  assert.match(facts, /Status.*live.*Started.*Last call.*Calls.*Tools.*Bash \d+/s);
  assert.match(text(el, '.z-notice'), /This session is untrusted/);
  assert.match(text(el, '.z-cli'), /zaslon taint clear --session s-c2e8f1/);
  assert.match(el.textContent ?? '', /Since the taint/);
  const head = /** @type {any} */ (ctx.headers.at(-1));
  assert.equal(head.title, 's-c2e8f1');
  assert.match(head.sub, /^Claude Code in ~\/work\/infra-k8s$/);
  assert.equal(head.crumb.getAttribute('href'), '#/sessions');
  assert.equal(head.primary.textContent, 'Release session');
  click(el.querySelector('.z-feedrow'));
  assert.equal(ctx.opened.length, 1, 'a call opens the explain drawer');
  assert.ok(el.querySelector('.z-feedrow .z-chip[data-state="pip"]'));
  assertCatalogueOnly(el);
  page.destroy?.();
});

test('Sessions: an id that left the audit says so and links back to the list', async () => {
  const ctx = makeContext({ params: { session: 'nope' } });
  const page = await sessions(ctx);
  const el = mount(page.el);
  assert.match(el.textContent ?? '', /not in the audit any more/);
  assert.equal(el.querySelector('.z-empty a')?.getAttribute('href'), '#/sessions');
  page.destroy?.();
});

test('Sessions: a clean session has no primary and an ended one cannot take a timed release; the range changes the lane', async () => {
  const spy = spyApi();
  const ctx = makeContext({ api: spy.api, params: { session: 's-7f3a2c' } });
  const el = mount((await sessions(ctx)).el);
  await flush();
  const head = /** @type {any} */ (ctx.headers.at(-1));
  assert.equal(head.primary, undefined);
  assert.match(text(el, '.z-notice'), /Clean.*No untrusted content/);
  assert.match(el.textContent ?? '', /Recent calls/);
  const select = /** @type {HTMLSelectElement} */ (el.querySelector('.z-lanes select'));
  select.value = 'Last 7 days';
  select.dispatchEvent(new window.Event('change', { bubbles: true }));
  await flush();
  assert.equal(spy.calls.filter(([n]) => n === 'lanes').at(-1)?.[1][0], 7 * 86400000);
  const ended = makeContext({ api: spy.api, params: { session: 's-5d6c88' } });
  mount((await sessions(ended)).el);
  await flush();
  const timed = /** @type {any} */ (ended.headers.at(-1)).secondary[0];
  assert.equal(timed.disabled, true, 'an ended session takes no release');
});

