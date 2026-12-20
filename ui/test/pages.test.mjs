import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { flush, makeContext, spyApi } from './helpers/app.mjs';
import { render as overview } from '../pages/overview.js';
import { render as activity } from '../pages/activity.js';
import { render as sessions } from '../pages/sessions.js';
import { render as search } from '../pages/search.js';
import { INTERACTIVE } from './helpers/catalogue.mjs';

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

test('Overview: greeting, Needs you, and four quiet sections that remember how they were left', async () => {
  const ctx = makeContext();
  await ctx.needs.refresh();
  const page = await overview(ctx);
  const el = mount(page.el);
  assert.match(text(el, '.z-greeting'), /Good (morning|afternoon|evening)\. \d+ decisions can use your attention/);
  assert.match(text(el, '.z-needstack'), /Needs you/);
  const titles = [...el.querySelectorAll('.z-section__title')].map((t) => t.textContent);
  assert.deepEqual(titles, ['Today', 'Live decisions', 'Running releases', 'Health']);
  const sections = [...el.querySelectorAll('.z-section')];
  assert.deepEqual(sections.map((s) => s.getAttribute('data-state')?.includes('open') ?? false), [true, false, false, false], 'only Today starts open');
  assert.match(text(el, '.z-section__summary'), /[\d,]+ decisions in 24 h/);
  click(sections[2].querySelector('.z-section__head'));
  assert.equal(JSON.parse(ctx.storage.get('zaslon-ui-sections') ?? '{}').releases, true);
  const stats = text(el, '.z-stats');
  assert.match(stats, /allow \d+.*ask \d+.*deny \d+.*releases 3.*tainted \d.*hook p50 3\.4 ms/s);
  assert.ok(el.querySelectorAll('.z-stats .z-ring').length === 1, 'the next release shows its countdown');
  const hints = [...el.querySelectorAll('.z-stats [title]')].map((n) => n.getAttribute('title'));
  assert.ok(hints.some((h) => /release lifts the asks/.test(h ?? '')) && hints.some((h) => /tainted session has read/.test(h ?? '')), 'the terms release and taint are explained on hover');
  const stops = [...el.querySelectorAll('.z-stack[data-justify="between"]')].find((n) => /Top stops/.test(n.textContent ?? ''));
  assert.ok(stops, 'the top stops row spreads its two parts');
  assert.match(stops.firstElementChild?.textContent ?? '', /Top stops/);
  assert.match(stops.lastElementChild?.textContent ?? '', /^All [\d,]+ denies$/, 'the link to all denies is its own part on the right, not a loose item that wraps');
  assertCatalogueOnly(el);
  page.destroy?.();
  const second = await overview(ctx);
  const again = mount(second.el);
  assert.equal(again.querySelectorAll('.z-section')[2].getAttribute('data-state')?.includes('open'), true, 'the choice is remembered');
  second.destroy?.();
});

test('Overview: the share breakdown shows the top three deciders, folds the rest into Other and opens Activity on a click', async () => {
  const ctx = makeContext();
  await ctx.needs.refresh();
  const page = await overview(ctx);
  const el = mount(page.el);
  const rows = [...el.querySelectorAll('.z-breakdown__row')].filter((r) => !r.classList.contains('z-breakdown__other') && r.getAttribute('data-state') !== 'sub');
  assert.equal(rows.length, 3);
  assert.match(text(el, '.z-breakdown__other'), /Other \(2\)/, 'the fourth decider and the sum the server calls other');
  assert.equal(text(el, '.z-breakdown__title'), 'Decided by, last 24 h');
  click(rows[0]);
  assert.equal(ctx.went[0][0], 'activity');
  assert.ok(ctx.went[0][1]?.decided_by, 'a row opens Activity on that decider');
  click(el.querySelector('.z-breakdown__other'));
  click([...el.querySelectorAll('.z-breakdown__row[data-state~="sub"]')].find((r) => /Other/.test(r.textContent ?? '')) ?? null);
  assert.deepEqual(ctx.went.at(-1), ['activity', {}], 'the summed Other row opens Activity unfiltered');
  page.destroy?.();
});

test('Overview: live decisions list the newest first, wait behind a pill while paused, and flush in order', async () => {
  const spy = spyApi({ live: false });
  const ctx = makeContext({ api: spy.api });
  await ctx.needs.refresh();
  const page = await overview(ctx);
  const el = mount(page.el);
  await flush();
  const list = /** @type {HTMLElement} */ (el.querySelector('.z-feed__list'));
  assert.equal(list.children.length, 10);
  const pause = /** @type {HTMLElement} */ ([...el.querySelectorAll('.z-feed .z-button')].find((b) => b.textContent === 'Pause'));
  pause.click();
  assert.equal(text(el, '.z-feed__status'), 'Paused');
  const a = spy.fake.emitEntry();
  const b = spy.fake.emitEntry();
  assert.equal(list.children.length, 10, 'nothing moves while paused');
  assert.equal(text(el, '.z-feed__new'), '2 new');
  pause.click();
  assert.equal(list.children.length, 12);
  assert.equal(list.children[0].querySelector('.z-feedrow__cmd')?.textContent, b.preview);
  assert.equal(list.children[1].querySelector('.z-feedrow__cmd')?.textContent, a.preview);
  spy.fake.emitEntry();
  assert.equal(list.children.length, 13, 'live again: new rows come in at once');
  click(list.querySelector('.z-feedrow'));
  assert.equal(ctx.opened.length, 1);
  page.destroy?.();
});

test('Activity: facets with counts, filters add chips, the list follows, the next page', async () => {
  const spy = spyApi();
  const ctx = makeContext({ api: spy.api });
  const page = activity(ctx);
  const el = mount(page.el);
  await flush();
  const total = Number(text(el, '.z-text[data-num]').replace(/[^0-9]/g, ''));
  const first = el.querySelectorAll('.z-feed__audit .z-feedrow').length;
  assert.ok(total > 3 * first, 'the fake log is longer than three pages');
  assert.match(text(el, '.z-feed__foot'), /Show more \([\d,]+\)/, 'without an observer the foot offers a button');
  click(el.querySelector('.z-feed__foot .z-button'));
  await flush();
  assert.ok(el.querySelectorAll('.z-feed__audit .z-feedrow').length > first, 'the next page is added below the first');
  const ask = /** @type {HTMLElement} */ (el.querySelector('[data-id="verdict"][data-value="ask"]'));
  ask.click();
  await flush();
  assert.equal(el.querySelector('.z-filterchips .z-quickchip')?.textContent, 'Verdict: ask ×');
  assert.deepEqual([...el.querySelectorAll('.z-facets__toggle')].map((t) => t.firstChild?.textContent), ['Verdict', 'Decided by', 'Project', 'Agent', 'Subagent type', 'Session', 'Tool', 'Rule', 'Confirmed via']);
  assert.ok(el.querySelectorAll('.z-hourbars__bin').length > 24 && /asks and denies per/.test(text(el, '.z-hourbars__axis')), 'the chart shows hours, not days');
  const rows = [...el.querySelectorAll('.z-feed__audit .z-feedrow .z-chip')];
  assert.ok(rows.length > 0 && rows.every((c) => c.textContent === 'ask'));
  assert.equal(spy.calls.filter(([n]) => n === 'audit').at(-1)?.[1][0].cursor, undefined, 'a new filter starts at the first page again');
  click(el.querySelector('.z-filterchips .z-quickchip'));
  await flush();
  assert.ok(el.querySelector('.z-filterchips .z-quickchip') === null);
  assertCatalogueOnly(el);
  page.destroy?.();
});

test('Activity: a route parameter presets a facet, the search box filters after a short pause, Other holds the long tail', async () => {
  const ctx = makeContext({ params: { rule: 'git.push-force' } });
  const page = activity(ctx);
  const el = mount(page.el);
  await flush();
  assert.equal(el.querySelector('.z-filterchips .z-quickchip')?.textContent, 'Rule: git.push-force ×');
  assert.ok([...el.querySelectorAll('.z-feed__audit .z-feedrow__rule')].every((r) => r.textContent === 'git.push-force'));
  assert.ok(el.querySelectorAll('.z-facets__other').length >= 1, 'long facets fold into Other');
  const input = /** @type {HTMLInputElement} */ (el.querySelector('input[aria-label="Search audit"]'));
  input.value = 'zzz-no-such-command';
  input.dispatchEvent(new window.Event('input', { bubbles: true }));
  await flush();
  assert.ok(el.querySelector('.z-empty') === null, 'not before the pause');
  clock.tick(150);
  await flush();
  assert.match(text(el, '.z-empty'), /No entries match these filters\./);
  assert.match(text(el, '.z-empty .z-cli'), /zaslon audit --since 7d/);
  document.activeElement instanceof HTMLElement && document.activeElement.blur();
  page.focusSearch?.();
  assert.equal(document.activeElement, input);
});

test('Sessions: an id that left the audit says so and offers the newest session', async () => {
  const ctx = makeContext({ params: { session: 'nope' } });
  const page = await sessions(ctx);
  const el = mount(page.el);
  assert.match(el.textContent ?? '', /not in the audit any more/);
  const back = [...el.querySelectorAll('.z-empty button')].find((b) => /newest session/.test(b.textContent ?? ''));
  assert.ok(back, 'a way back');
  click(back);
  await flush();
  assert.ok(!/not in the audit any more/.test(el.textContent ?? ''));
  page.destroy?.();
});

test('Sessions: lanes, a list and the detail of the picked session', async () => {
  const ctx = makeContext({ params: { session: 's-c2e8f1' } });
  const page = await sessions(ctx);
  const el = mount(page.el);
  assert.equal(el.querySelectorAll('.z-lanes__lane').length, 7, 'axis plus six sessions');
  assert.equal(el.querySelectorAll('.z-sessionlist__item').length, 6);
  assert.equal(el.querySelector('.z-sessionlist__item[aria-pressed="true"]')?.getAttribute('data-id'), 's-c2e8f1');
  const facts = text(el, '.z-facts');
  assert.match(facts, /Taint.*Tainted\. Asks stay asks/s);
  assert.match(facts, /Agent.*Claude Code.*Directory.*~\/work\/infra-k8s/s);
  assert.match(facts, /Tools.*Bash \d+/s);
  assert.match(text(el, '.z-cli'), /zaslon taint clear --session s-c2e8f1/);
  click(el.querySelectorAll('.z-sessionlist__item')[0]);
  await flush();
  assert.match(text(el, '.z-facts'), /Taint.*Clean/s);
  assert.ok(el.querySelector('.z-cli') === null);
  const release = [...el.querySelectorAll('.z-button')].find((b) => /Release this session/.test(b.textContent ?? ''));
  click(release ?? null);
  assert.deepEqual(ctx.went.at(-1), ['approvals', { release: 'session', session: 's-7f3a2c' }]);
  click(el.querySelector('.z-lanes__label'));
  await flush();
  const tick = el.querySelector('.z-lanes__tick');
  if (tick) { click(tick); await flush(); assert.equal(ctx.opened.length, 1); }
  assertCatalogueOnly(el);
  page.destroy?.();
});

test('Sessions: an ended session has no release button action and the range changes the lanes', async () => {
  const spy = spyApi();
  const ctx = makeContext({ api: spy.api });
  const el = mount((await sessions(ctx)).el);
  click(el.querySelectorAll('.z-sessionlist__item')[3]);
  await flush();
  const release = /** @type {HTMLButtonElement} */ ([...el.querySelectorAll('.z-button')].find((b) => /Release this session/.test(b.textContent ?? '')));
  assert.equal(release.disabled, true);
  assert.match(text(el, '.z-sdetail, .z-card:last-child'), /ended/);
  const select = /** @type {HTMLSelectElement} */ (el.querySelector('.z-lanes select'));
  select.value = 'Last 7 days';
  select.dispatchEvent(new window.Event('change', { bubbles: true }));
  await flush();
  assert.equal(spy.calls.filter(([n]) => n === 'lanes').at(-1)?.[1][0], 7 * 86400000);
});

test('Search: intro with suggestions, results by rule with the reason, by session, and nothing found', async () => {
  const ctx = makeContext();
  const page = search(ctx);
  const el = mount(page.el);
  await flush();
  assert.match(text(el, '.z-empty'), /exact text plus a synonym table/);
  const suggestion = [...el.querySelectorAll('.z-empty .z-button')].find((b) => b.textContent === 'kubernetes secrets');
  click(suggestion ?? null);
  await flush();
  assert.equal(/** @type {HTMLInputElement} */ (el.querySelector('input')).value, 'kubernetes secrets');
  assert.match(text(el, '.z-text[data-tone="dim"]'), /\d+ rules, \d+ audit entries/);
  const groups = [...el.querySelectorAll('.z-searchgroup')];
  assert.ok(groups.length > 0 && groups.length <= 8);
  const k8s = groups.find((g) => g.textContent?.includes('k8s.read-secret'));
  assert.ok((k8s?.querySelector('.z-searchgroup__why')?.textContent ?? '').length > 10, 'the rule sentence stays');
  const chips = [...(k8s?.querySelectorAll('.z-searchgroup__matched .z-tag') ?? [])].map((c) => c.textContent);
  assert.ok(chips.length > 0 && chips.every((c) => c && !/^Matched /.test(c)), 'the matched words are chips, not a sentence');
  assert.match(k8s?.querySelector('.z-searchgroup__actions')?.textContent ?? '', /Showing \d+ of [\d,.\u202f ]+\d/, 'a group that shows few of many says so');
  for (const row of k8s?.querySelectorAll('.z-feedrow__time') ?? []) assert.doesNotMatch(row.textContent ?? '', /:\d\d:\d\d/, 'no seconds, the time is not cut');
  assert.ok((k8s?.querySelectorAll('.z-feedrow').length ?? 0) <= 3);
  const open = [...(k8s?.querySelectorAll('.z-button') ?? [])].find((b) => b.textContent === 'Open rule');
  click(open ?? null);
  assert.deepEqual(ctx.went.at(-1), ['rules', { rule: 'k8s.read-secret' }]);
  click([...(k8s?.querySelectorAll('.z-button') ?? [])].find((b) => b.textContent === 'All in Activity') ?? null);
  assert.deepEqual(ctx.went.at(-1), ['activity', { rule: 'k8s.read-secret' }]);
  click([...el.querySelectorAll('.z-segmented__item')].find((b) => b.textContent === 'Group by session') ?? null);
  await flush();
  assert.ok([...el.querySelectorAll('.z-searchgroup__head')].every((h) => /s-[0-9a-f]{6}/.test(h.textContent ?? '')));
  const input = /** @type {HTMLInputElement} */ (el.querySelector('input'));
  input.value = 'zzzz';
  input.dispatchEvent(new window.Event('input', { bubbles: true }));
  clock.tick(150);
  await flush();
  assert.match(text(el, '.z-empty'), /^Nothing found for "zzzz"\./);
  assert.match(text(el, '.z-empty'), /Try a rule id such as git\.push-force/, 'the way forward names a rule id from the config');
  assert.ok([...el.querySelectorAll('.z-empty .z-button')].some((b) => b.textContent === 'force push'), 'the same example chips as the first state');
  assertCatalogueOnly(el);
  page.destroy?.();
});

test('Search: the route query runs at once and the field gets the focus', async () => {
  const ctx = makeContext({ params: { q: 'force push' } });
  const el = mount(search(ctx).el);
  await flush();
  assert.ok(el.querySelector('.z-searchgroup'));
  clock.tick(1);
  assert.equal(document.activeElement, el.querySelector('input'));
});
