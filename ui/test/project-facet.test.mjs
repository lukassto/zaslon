import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { flush, makeContext, spyApi } from './helpers/app.mjs';
import { render as activity } from '../pages/activity.js';
import { render as sessions } from '../pages/sessions.js';
import { render as search } from '../pages/search.js';
import { FACETS, chipsOf, fromParams, paramsOf, toggle, valueLabel } from '../pages/activity-model.js';
import { homePath } from '../lib/format.js';
import { syncParams } from '../lib/urlstate.js';
import { activityParams, exportParams } from '../api/api.js';
import { fakeSearch } from '../api/fake-search.js';
import { createFakeApi } from '../api/fake-server.js';

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => { dom = installDom(); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

const PROJECT = '~/work/payments-api';
/** @param {Node} el @returns {HTMLElement} */
const mount = (el) => /** @type {HTMLElement} */ (document.body.appendChild(el));
const projectCalls = (/** @type {ReturnType<typeof spyApi>} */ spy, /** @type {string} */ name) => spy.calls.filter(([n]) => n === name);

test('homePath: a home folder is ~, anything else stays as the server sent it', () => {
  const cases = [
    ['/Users/ada/work/app', '~/work/app'], ['/home/ada/app', '~/app'], ['/root/app', '~/app'], ['/Users/ada', '~'],
    ['C:\\Users\\ada\\app', '~\\app'], ['/srv/app', '/srv/app'], ['/Users', '/Users'], ['/Usersx/ada/app', '/Usersx/ada/app'],
    ['~/work/app', '~/work/app'], ['', ''],
  ];
  for (const [path, want] of cases) assert.equal(homePath(path), want, path);
});

test('Project facet: it is one of the facets, its value shows without the home folder, one value per selection, and it makes a chip', () => {
  assert.ok(FACETS.some((f) => f.id === 'project'));
  assert.equal(valueLabel('project', '/Users/ada/work/app'), '~/work/app');
  assert.deepEqual(toggle(toggle({}, 'project', '/a'), 'project', '/b'), { project: ['/b'] });
  assert.deepEqual(chipsOf({ project: ['/Users/ada/app'] }).map((c) => c.label), ['Project: ~/app']);
});

test('URL state: the facets of a selection round trip through the address parameters', () => {
  const selected = { verdict: ['ask'], project: ['/work/app'] };
  assert.deepEqual(paramsOf(selected), { verdict: 'ask', project: '/work/app' });
  assert.deepEqual(fromParams(paramsOf(selected)), selected);
  assert.deepEqual(paramsOf({}), {});
  assert.deepEqual(fromParams({ project: '' }), {}, 'an empty value is no filter');
});

test('URL state: the address is replaced without a new history entry and without a hash change event, empty values drop out', () => {
  let fired = 0;
  window.addEventListener('hashchange', () => { fired += 1; });
  const before = window.history.length;
  syncParams('activity', { project: '/work/app', verdict: undefined, q: '' });
  assert.equal(window.location.hash, '#/activity?project=%2Fwork%2Fapp');
  syncParams('activity', {});
  assert.equal(window.location.hash, '#/activity');
  assert.equal(window.history.length, before);
  assert.equal(fired, 0);
});

test('Request parameters: the project goes to the list, the export and the sessions', () => {
  const q = { rangeMs: 1000, filters: { project: ['/work/app'] } };
  assert.equal(new URLSearchParams(activityParams(q, 5000)).get('project'), '/work/app');
  assert.equal(new URLSearchParams(exportParams(q, 'csv', 5000)).get('project'), '/work/app');
});

test('Activity: the Project facet counts, a choice filters list and chip and writes the address, a bookmark opens filtered', async () => {
  const spy = spyApi();
  const page = activity(makeContext({ api: spy.api }));
  const el = mount(page.el);
  await flush();
  const toggleOf = () => [...el.querySelectorAll('.z-facets__toggle')].find((n) => n.firstChild?.textContent === 'Project');
  assert.ok(toggleOf(), 'the group is there, folded like the other secondary ones');
  /** @type {HTMLElement} */ (toggleOf()).click();
  const options = [...el.querySelectorAll('.z-facets__option[data-id="project"]')];
  assert.ok(options.length >= 2, 'the fake log has several projects');
  assert.ok(options.every((o) => /\d/.test(o.querySelector('.z-facets__num')?.textContent ?? '')), 'each option has its count');
  const total = (/** @type {HTMLElement} */ n) => Number((n.querySelector('.z-text[data-num]')?.textContent ?? '').replace(/[^0-9]/g, ''));
  const all = total(el);
  const pick = /** @type {HTMLElement} */ (el.querySelector(`[data-id="project"][data-value="${PROJECT}"]`));
  pick.click();
  await flush();
  assert.equal(projectCalls(spy, 'audit').at(-1)?.[1][0].filters.project[0], PROJECT);
  assert.ok(total(el) > 0 && total(el) < all, 'the count follows the project');
  assert.equal(el.querySelector('.z-filterchips .z-quickchip')?.textContent, `Project: ${PROJECT} ×`);
  assert.match(window.location.hash, /^#\/activity\?project=/);
  assert.equal(decodeURIComponent(window.location.hash.split('=')[1]), PROJECT);
  /** @type {HTMLElement} */ (el.querySelector('.z-filterchips .z-quickchip')).click();
  await flush();
  assert.equal(window.location.hash, '#/activity', 'removing the chip clears the address');
  page.destroy?.();

  const bookmarked = activity(makeContext({ api: spy.api, params: { project: PROJECT } }));
  const again = mount(bookmarked.el);
  await flush();
  assert.equal(projectCalls(spy, 'audit').at(-1)?.[1][0].filters.project[0], PROJECT, 'the first request is already filtered');
  assert.equal(again.querySelector('.z-filterchips .z-quickchip')?.textContent, `Project: ${PROJECT} ×`);
  assert.ok(total(again) > 0 && total(again) < all, 'the list is the filtered one');
  bookmarked.destroy?.();
});

test('Sessions: a project choice lists only its sessions, keeps the address, and a bookmark opens filtered', async () => {
  const spy = spyApi();
  const page = await sessions(makeContext({ api: spy.api }), { pageSize: 50 });
  const el = mount(page.el);
  await flush();
  const select = /** @type {HTMLSelectElement} */ (el.querySelector('select[aria-label="Project"]'));
  const values = [...select.options].map((o) => o.value);
  assert.equal(values[0], '', 'All projects comes first');
  assert.ok(values.includes(PROJECT));
  const everyone = el.querySelectorAll('.z-sessionlist__item').length;
  select.value = PROJECT;
  select.dispatchEvent(new window.Event('change'));
  await flush();
  assert.equal(projectCalls(spy, 'sessionsPage').at(-1)?.[1][0].project, PROJECT);
  const shown = [...el.querySelectorAll('.z-sessionlist__cwd')].map((c) => c.textContent);
  assert.ok(shown.length > 0 && shown.length < everyone && shown.every((c) => c === PROJECT));
  assert.match(window.location.hash, /^#\/sessions\?project=/);
  select.value = '';
  select.dispatchEvent(new window.Event('change'));
  await flush();
  assert.equal(el.querySelectorAll('.z-sessionlist__item').length, everyone);
  assert.equal(window.location.hash, '#/sessions?session=' + encodeURIComponent(/** @type {string} */ (el.querySelector('.z-sessionlist__item[aria-pressed="true"]')?.getAttribute('data-id'))));
  page.destroy?.();

  const bookmarked = await sessions(makeContext({ api: spy.api, params: { project: PROJECT } }), { pageSize: 50 });
  const filtered = mount(bookmarked.el);
  await flush();
  assert.equal(projectCalls(spy, 'sessionsPage').at(-1)?.[1][0].project, PROJECT);
  assert.equal(/** @type {HTMLSelectElement} */ (filtered.querySelector('select[aria-label="Project"]')).value, PROJECT);
  bookmarked.destroy?.();
});

test('Sessions: a project with no session says so', async () => {
  const spy = spyApi();
  const page = await sessions(makeContext({ api: spy.api, params: { project: '/nowhere' } }), { pageSize: 50 });
  const el = mount(page.el);
  await flush();
  assert.equal(el.querySelectorAll('.z-sessionlist__item').length, 0);
  page.destroy?.();
});

test('Search: the project is sent with the words, written to the address, and a bookmark keeps both', async () => {
  const spy = spyApi();
  const page = search(makeContext({ api: spy.api, params: { q: 'force push' } }), { autoLoadCap: Infinity });
  const el = mount(page.el);
  await flush();
  assert.equal(projectCalls(spy, 'search').at(-1)?.[1][2].project, '');
  const select = /** @type {HTMLSelectElement} */ (el.querySelector('select[aria-label="Project"]'));
  assert.ok([...select.options].some((o) => o.value === PROJECT));
  select.value = PROJECT;
  select.dispatchEvent(new window.Event('change'));
  await flush();
  const last = projectCalls(spy, 'search').at(-1)?.[1];
  assert.deepEqual([last?.[0], last?.[2].project], ['force push', PROJECT]);
  assert.equal(window.location.hash, `#/search?${new URLSearchParams({ q: 'force push', project: PROJECT })}`);
  page.destroy?.();

  const bookmarked = search(makeContext({ api: spy.api, params: { q: 'force push', project: PROJECT } }), { autoLoadCap: Infinity });
  const again = mount(bookmarked.el);
  await flush();
  assert.equal(projectCalls(spy, 'search').at(-1)?.[1][2].project, PROJECT);
  assert.equal(/** @type {HTMLSelectElement} */ (again.querySelector('select[aria-label="Project"]')).value, PROJECT);
  bookmarked.destroy?.();
});

test('Fake server: sessions, search and export honour the project like the real one', async () => {
  const api = createFakeApi({ live: false });
  const all = await api.sessionsPage({ limit: 100 });
  const mine = await api.sessionsPage({ limit: 100, project: PROJECT });
  assert.ok(mine.total > 0 && mine.total < all.total);
  assert.ok(mine.rows.every((s) => s.projects.includes(PROJECT)));
  assert.equal((await api.sessionsPage({ project: '/nowhere' })).total, 0);
  const bySession = await api.search('git', 'session', { project: PROJECT });
  assert.ok(bySession.groups.length > 0 && bySession.groups.every((g) => g.entries.length > 0));
  const full = await api.exportAudit({ rangeMs: 14 * 86400000, filters: {} }, 'jsonl');
  const part = await api.exportAudit({ rangeMs: 14 * 86400000, filters: { project: [PROJECT] } }, 'jsonl');
  assert.ok(part.rows > 0 && part.rows < full.rows);
  assert.ok(part.text.trim().split('\n').every((l) => JSON.parse(l).project === PROJECT));
});

test('Fake search: a project narrows the calls of a rule group and drops sessions without a call there', () => {
  const world = { rules: [{ id: 'git.push-force', summary: 'force push', pack: 'git', verdict: 'ask', source: 'builtin' }], sessions: [{ id: 's1' }, { id: 's2' }],
    events: [{ event: 'pre', rule: 'git.push-force', session: 's1', project: '/a', preview: 'git push --force', shape: '' }, { event: 'pre', rule: 'git.push-force', session: 's2', project: '/b', preview: 'git push --force', shape: '' }] };
  const w = /** @type {any} */ (world);
  assert.equal(fakeSearch(w, new URLSearchParams('q=force')).groups[0].count, 2);
  assert.equal(fakeSearch(w, new URLSearchParams('q=force&project=/a')).groups[0].count, 1);
  assert.deepEqual(fakeSearch(w, new URLSearchParams('q=force&group=session&project=/b')).groups.map((g) => g.key), ['s2']);
});
