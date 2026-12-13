import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { httpFake } from './helpers/http-fake.mjs';
import { createFakeApi } from '../api/fake.js';
import { ApiError, CSRF_HEADER, auditParams, createHttpApi, fill } from '../api/api.js';

const DAY = 86400000;
/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => { dom = installDom(); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

/** @type {{ name: string, make: () => import('../api/api.js').Api, calls?: any[] }[]} */
const implementations = [
  { name: 'fake', make: () => createFakeApi({ live: false }) },
  { name: 'http client over the fake', make: () => createHttpApi({ fetch: httpFake(createFakeApi({ live: false })), csrf: () => 'tok' }) },
];

for (const { name, make } of implementations) {
  test(`${name}: status and overview carry the shapes the pages read`, async () => {
    const api = make();
    const status = await api.status();
    assert.equal(typeof status.product, 'string');
    assert.equal(status.armed, false);
    const o = await api.overview();
    assert.ok(o.day.allow > o.day.deny, 'most decisions are allows');
    assert.equal(o.decidedBy.reduce((n, d) => n + d.count, 0), o.day.allow + o.day.ask + o.day.deny);
    assert.ok(o.checks.some((c) => c.status !== 'pass'));
  });

  test(`${name}: needs can be decided and the server says so`, async () => {
    const api = make();
    const before = await api.needs();
    assert.ok(before.length >= 5);
    for (const n of before) {
      assert.ok(n.title && n.approve && n.dismiss && n.subject.cmd, `${n.id} is complete`);
      assert.ok(n.evidence.every((e) => e.length === 2));
    }
    const events = [];
    const stop = api.watch((e) => events.push(e.type));
    assert.deepEqual(await api.decideNeed(before[0].id, 'approve'), { ok: true });
    stop();
    assert.equal((await api.needs()).length, before.length - 1);
    if (name === 'fake') assert.deepEqual(events, ['needs']);
  });

  test(`${name}: audit filters by facet, range and text, and facets ignore their own selection`, async () => {
    const api = make();
    const all = await api.audit({ rangeMs: 7 * DAY, limit: 50 });
    assert.equal(all.rows.length, 50);
    assert.ok(all.total > 50);
    assert.equal(all.hours.length, 24);
    assert.equal(Object.values(all.facets.verdict).reduce((a, b) => a + b, 0), all.total);
    const asks = await api.audit({ rangeMs: 7 * DAY, filters: { verdict: ['ask'] } });
    assert.ok(asks.rows.length > 0 && asks.rows.every((e) => e.verdict === 'ask'));
    assert.deepEqual(asks.facets.verdict, all.facets.verdict, 'the verdict facet still shows every verdict');
    assert.ok(Object.keys(asks.facets.rule).every((r) => all.facets.rule[r] >= asks.facets.rule[r]));
    const day = await api.audit({ rangeMs: DAY });
    assert.ok(day.total < (await api.audit({ rangeMs: 14 * DAY })).total);
    const text = await api.audit({ rangeMs: 14 * DAY, q: 'kubectl' });
    assert.ok(text.total > 0 && text.rows.every((e) => /kubectl/i.test(e.cmd + e.rule + e.session)));
  });

  test(`${name}: explain, dry run and unknown ids`, async () => {
    const api = make();
    const row = (await api.audit({ rangeMs: DAY, limit: 1 })).rows[0];
    const ex = await api.explain(row.id);
    assert.equal(ex?.entry.id, row.id);
    assert.ok(ex.evaluation.hits.length === 0 || ex.evaluation.hits[0].id === ex.evaluation.rule.id);
    assert.equal(await api.explain('e-nope'), null);
    const force = await api.evaluate('git push --force origin main');
    assert.equal(force.rule.id, 'git.push-force');
    assert.equal(force.rule.verdict, 'ask');
    assert.deepEqual(force.span, { start: 0, end: 'git push --force'.length });
    assert.equal((await api.evaluate('rm -rf ~/')).rule.verdict, 'deny');
    assert.equal((await api.evaluate('echo hello')).rule.id, 'base.unmatched');
  });

  test(`${name}: sessions, detail and lanes`, async () => {
    const api = make();
    const sessions = await api.sessions();
    assert.ok(sessions.some((s) => s.live) && sessions.some((s) => s.taint));
    const detail = await api.sessionDetail(sessions[0].id);
    assert.equal(detail?.session.id, sessions[0].id);
    assert.ok(detail.recent.length <= 8 && detail.recent.every((e) => e.session === sessions[0].id));
    assert.equal(await api.sessionDetail('s-none'), null);
    const lanes = await api.lanes(6 * 3600000);
    assert.equal(lanes.length, sessions.length);
    assert.ok(lanes.every((l) => l.ticks.every((t) => t.ts >= clock.now() - 6 * 3600000)));
  });

  test(`${name}: search resolves words to rules first and says why`, async () => {
    const api = make();
    assert.deepEqual(await api.search('', 'rule'), { rules: 0, entries: 0, groups: [] });
    const byRule = await api.search('kubernetes secrets', 'rule');
    assert.ok(byRule.groups.some((g) => g.key === 'k8s.read-secret' && /synonym|"secrets"/.test(g.why)));
    assert.ok(byRule.groups.every((g) => g.entries.length <= 3));
    const bySession = await api.search('kubernetes', 'session');
    assert.ok(bySession.groups.every((g) => g.session && g.count > 0));
    assert.equal((await api.search('zzzz-nothing', 'rule')).groups.length, 0);
  });

  test(`${name}: palette data, enable changes with a code, remembered confirmation`, async () => {
    const api = make();
    const p = await api.paletteData();
    assert.ok(p.rules.length > 10 && p.sessions.length > 0 && p.entries.length > 0 && p.synonyms.k8s);
    assert.equal((await api.enableChanges('12ab')).ok, false);
    assert.equal((await api.enableChanges('000000')).error, 'Code rejected. Nothing was changed.');
    assert.equal((await api.status()).armed, false);
    const ok = await api.enableChanges('123456');
    assert.ok(ok.ok && ok.graceMs > 0);
    assert.equal((await api.status()).armed, true);
    assert.ok((await api.confirmWrite()).ok, 'no code needed while the confirmation is remembered');
    await api.endGrace();
    assert.equal((await api.confirmWrite()).ok, false);
    await api.disableChanges();
    assert.equal((await api.status()).armed, false);
  });
}

test('fake: live entries arrive on the clock and stop after unsubscribe', () => {
  const api = createFakeApi();
  const seen = [];
  const stop = api.watch((e) => e.type === 'entry' && seen.push(e.entry.id));
  clock.tick(9000);
  assert.equal(seen.length, 2);
  stop();
  clock.tick(9000);
  assert.equal(seen.length, 2);
});

test('http client: paths, CSRF on writes only, errors and 404 as null', async () => {
  const log = { calls: /** @type {any[]} */ ([]) };
  const api = createHttpApi({ fetch: httpFake(createFakeApi({ live: false }), log), csrf: () => 'tok' });
  await api.status();
  await api.decideNeed('a b', 'dismiss');
  await api.explain('e-nope');
  assert.deepEqual(log.calls.map((c) => [c.method, c.url, c.csrf]), [['GET', '/api/status', null], ['POST', '/api/needs/a%20b/dismiss', 'tok'], ['GET', '/api/entries/e-nope/explain', null]]);
  assert.equal(CSRF_HEADER, 'X-Zaslon-Csrf');
  const failing = createHttpApi({ fetch: /** @type {typeof fetch} */ (async () => new Response('denied', { status: 403 })), csrf: () => '' });
  await assert.rejects(failing.status(), (e) => e instanceof ApiError && e.status === 403 && e.message === 'denied');
});

test('http client: query strings and server events', () => {
  assert.equal(auditParams({ rangeMs: 5, q: 'a b', filters: { verdict: ['ask', 'deny'], rule: ['x'] }, limit: 20 }), 'range_ms=5&q=a+b&limit=20&verdict=ask&verdict=deny&rule=x');
  assert.equal(fill('/api/x/{id}', { id: 'a/b' }), '/api/x/a%2Fb');
  const listeners = {};
  let closed = false;
  const api = createHttpApi({ fetch: /** @type {typeof fetch} */ (async () => new Response('{}')), csrf: () => '', eventSource: () => ({ addEventListener: (t, f) => { listeners[t] = f; }, close: () => { closed = true; } }) });
  const got = [];
  const stop = api.watch((e) => got.push(e.type));
  listeners.message({ data: '{"type":"needs"}' });
  stop();
  assert.deepEqual(got, ['needs']);
  assert.ok(closed);
});
