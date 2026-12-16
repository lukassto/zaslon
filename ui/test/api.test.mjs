import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { createFakeApi, createFakeServer } from '../api/fake-server.js';
import { ApiError, CSRF_HEADER, activityParams, createHttpApi, fill } from '../api/api.js';
import { entryOf, errorText, needOf, releaseOf, sessionOf } from '../api/contract.js';
import { decidedBy } from '../lib/audit.js';

const DAY = 86400000;
/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => { dom = installDom(); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

/** The client over the fake server, with every request recorded. */
function client(options = { live: false }) {
  const server = createFakeServer(options);
  /** @type {{ method: string, url: string, token: string | null }[]} */
  const log = [];
  const api = createHttpApi({ fetch: async (input, init) => {
    log.push({ method: init?.method ?? 'GET', url: String(input), token: /** @type {any} */ (init?.headers)?.[CSRF_HEADER] ?? null });
    return server.fetch(input, init);
  }, csrf: () => 'tok', now: () => clock.now(), eventSource: server.eventSource });
  return { api, server, log };
}

test('session, health and overview come through as the contract sends them', async () => {
  const { api } = client();
  const s = await api.session();
  assert.deepEqual([s.read_only, s.changes_enabled, s.idle_timeout_seconds], [true, false, 1800]);
  const h = await api.health();
  assert.ok(h.summary.fail === 1 && h.checks.some((c) => c.id === 'host.hook.pre'));
  const o = await api.overview(1);
  assert.equal(o.totals.calls, o.totals.allow + o.totals.ask + o.totals.deny);
  assert.ok(o.series.length >= 7 && o.breakdowns.rules.buckets.at(-1)?.other === true);
});

test('Needs you: wire items become cards with words, evidence from the suggestion and only the actions the server offers', async () => {
  const { api } = client();
  const needs = await api.needs();
  const learn = needs.find((n) => n.kind === 'learn_suggestion');
  assert.deepEqual(learn?.evidence.slice(0, 2), [['Allowed', '23 times on 3 days'], ['Project', '~/work/payments-api']]);
  assert.equal(learn?.sample, 'pnpm install --frozen-lockfile');
  assert.equal(learn?.subject?.cmd, 'pnpm install --frozen-lockfile');
  assert.match(learn?.approve ?? '', /^Approve for 14 days: /);
  assert.equal(learn?.loosens, 'matching asks run without a prompt.');
  assert.deepEqual(learn?.actions, ['approve', 'dismiss', 'later']);
  const probation = needs.find((n) => n.kind === 'probation_result');
  assert.deepEqual([probation?.type, probation?.kicker, probation?.actions, probation?.approve], ['probation', 'Approval suspended', ['open', 'dismiss', 'later'], '']);
  assert.deepEqual(probation?.evidence.map(([k]) => k), ['Scope', 'Project', 'Ran', 'Probation saw', 'Created']);
  const toolclass = needs.find((n) => n.kind === 'tool_classification');
  assert.deepEqual([toolclass?.type, toolclass?.kicker, toolclass?.actions], ['toolclass', 'Unknown tool', ['approve', 'dismiss', 'later']]);
  assert.equal(needs.find((n) => n.kind === 'health' && n.title.startsWith('index'))?.kicker, 'Health problem');
  assert.equal(needs.find((n) => n.kind === 'health' && n.title.startsWith('host.hook.pre'))?.kicker, 'Health notice');
  const bare = needOf({ id: 'x', kind: 'taint', severity: 'warn', title: 't', detail: 'd', project: '', created: new Date(0).toISOString(), ref: { type: 'session', id: 's' }, actions: [], snoozed_until: null, evidence: [], sample: '', rule: '', approve: '', dismiss: '', loosens: '' });
  assert.deepEqual(bare.actions, ['dismiss', 'later'], 'a card without actions can still be put aside');
});

test('deciding a card: learn apply and dismiss, a snooze for the others, and the server refusing while read-only', async () => {
  const { api, server, log } = client();
  const needs = await api.needs();
  const learn = /** @type {import('../api/types.js').Need} */ (needs.find((n) => n.id === 'ln-ls-1'));
  assert.deepEqual(await api.decideNeed(learn, 'approve'), { ok: false, error: 'Changes are not enabled. Switch on "Enable changes" first.' });
  await api.setChanges(true);
  const approved = await api.decideNeed(learn, 'approve');
  assert.equal(approved.ok, true);
  assert.ok(approved.graceExpires && Date.parse(approved.graceExpires) > clock.now(), 'the answer carries the remembered confirmation');
  assert.ok(log.some((c) => c.method === 'POST' && c.url === '/api/v1/learn/ls-1/apply' && c.token === 'tok'));
  assert.deepEqual(await api.decideNeed(/** @type {any} */ (needs.find((n) => n.id === 'ln-ls-2')), 'dismiss'), { ok: true, graceExpires: null });
  assert.ok(server.state.dismissed.has('ls-2'));
  const health = /** @type {import('../api/types.js').Need} */ (needs.find((n) => n.kind === 'health'));
  assert.equal((await api.decideNeed(health, 'dismiss')).ok, true);
  assert.ok(log.some((c) => c.url === `/api/v1/needs-you/${health.id}/later`));
  assert.match((await api.decideNeed(health, 'approve')).error ?? '', /own page/);
  assert.equal((await api.needs()).some((n) => n.id === 'ln-ls-1' || n.id === health.id), false);
});

test('audit: decisions only, one value per facet, a text, a range, paging by cursor and facet counts as maps', async () => {
  const { api, log } = client();
  const first = await api.audit({ rangeMs: 7 * DAY, limit: 50 });
  assert.equal(first.rows.length, 50);
  assert.ok(first.total > 50 && first.next === '50');
  assert.ok(first.series.length > 0 && first.series.reduce((n, h) => n + h.allow + h.ask + h.deny, 0) === first.total, 'the hourly series covers the whole selection');
  for (const f of ['agent', 'session', 'confirmed_by']) assert.ok(Object.keys(first.facets[f]).length > 0, `${f} is counted`);
  assert.equal(first.facets.confirmed_by.none > 0, true);
  assert.ok(first.rows.every((e) => e.event === 'pre'));
  assert.equal(Object.values(first.facets.verdict).reduce((a, b) => a + b, 0), first.total);
  const second = await api.audit({ rangeMs: 7 * DAY, limit: 50, cursor: first.next });
  assert.notEqual(second.rows[0].id, first.rows[0].id);
  const asks = await api.audit({ rangeMs: 7 * DAY, filters: { verdict: ['ask', 'deny'] }, limit: 20 });
  assert.ok(asks.rows.every((e) => e.verdict === 'ask'), 'only the first value of a facet goes to the server');
  assert.deepEqual(asks.facets.verdict, first.facets.verdict, 'a facet ignores its own selection');
  const text = await api.audit({ rangeMs: 14 * DAY, q: 'kubectl', limit: 10 });
  assert.ok(text.total > 0 && text.rows.every((e) => /kubectl/.test(`${e.cmd}${e.rule}`)));
  assert.ok(log.at(-1)?.url.includes('event=pre') && log.at(-1)?.url.includes('q=kubectl'));
  assert.ok((await api.audit({ rangeMs: DAY })).total < (await api.audit({ rangeMs: 14 * DAY })).total);
  assert.equal(activityParams({ rangeMs: DAY, filters: { rule: ['a b'] }, limit: 5, cursor: '7' }, 0), `event=pre&since=${encodeURIComponent(new Date(-DAY).toISOString())}&limit=5&cursor=7&rule=a+b`);
});

test('explain: the log entry with its layers and matched part, an entry only the page knows, and an unknown one', async () => {
  const { api } = client();
  const row = (await api.audit({ rangeMs: 7 * DAY, filters: { rule: ['git.push-force'] }, limit: 1 })).rows[0];
  const x = await api.explain(row.id);
  assert.equal(x?.entry.id, row.id);
  assert.equal(x?.evaluation?.rule, 'git.push-force');
  assert.equal(x?.evaluation?.span?.start, 0);
  assert.ok((x?.evaluation?.span?.end ?? 0) > 'git push'.length);
  assert.ok(x?.evaluation?.layers.some((l) => l.decided));
  assert.match(x?.reasonText ?? '', /^Decided by git\.push-force/);
  const synthetic = { ...row, id: 'e-only-the-page-knows', cmd: 'kubectl delete pod x' };
  const y = await api.explain(synthetic);
  assert.equal(y?.entry.id, 'e-only-the-page-knows');
  assert.equal(y?.evaluation?.rule, 'k8s.delete');
  assert.equal(y?.reasonText, '');
  assert.equal(await api.explain('e-none'), null);
  const force = await api.evaluate('git push --force origin main');
  assert.deepEqual([force.verdict, force.rule, force.span], ['ask', 'git.push-force', { start: 0, end: 'git push --force'.length }]);
  assert.equal((await api.evaluate('echo hi')).rule, '');
});

test('sessions, one session and the lanes put together from sessions and their events', async () => {
  const { api } = client();
  const sessions = await api.sessions();
  assert.ok(sessions.some((s) => s.live) && sessions.some((s) => s.tainted));
  const d = await api.sessionDetail(sessions[0].id);
  assert.equal(d?.session.id, sessions[0].id);
  assert.ok(d && d.recent.length <= 8 && d.tools.length > 0);
  assert.equal(await api.sessionDetail('s-none'), null);
  const live = sessions.find((s) => s.id === 's-7f3a2c');
  assert.equal((await api.sessionDetail('s-7f3a2c'))?.release?.id, 'r-32', 'the running release of the session');
  assert.ok(live);
  const lanes = await api.lanes(6 * 3600000);
  assert.ok(lanes.length > 0 && lanes.length <= 8);
  assert.ok(lanes.every((l) => l.ticks.every((t) => t.ts >= clock.now() - 6 * 3600000)));
});

test('search: rules first with the reason, entries grouped by rule or by session, nothing for no words', async () => {
  const { api } = client();
  assert.deepEqual(await api.search('', 'rule'), { rules: 0, groups: [], next: '', total: 0 });
  const byRule = await api.search('kubernetes secrets', 'rule');
  const k8s = byRule.groups.find((g) => g.key === 'k8s.read-secret');
  assert.ok(k8s?.matched.some((m) => m.via === 'kubernetes') && k8s.matched.length <= 3, 'the words that matched, synonyms with their source');
  assert.ok(byRule.rules >= byRule.groups.length && byRule.total === byRule.rules);
  assert.ok(k8s && k8s.entries.length <= 3 && k8s.count >= k8s.entries.length);
  const bySession = await api.search('kubernetes', 'session');
  assert.ok(bySession.groups.length > 0 && bySession.groups.every((g) => g.session && g.count > 0));
  assert.equal((await api.search('zzzz-nothing', 'rule')).groups.length, 0);
});

const WIDE = 'secrets credentials kubernetes git install deploy delete force';

test('search: the groups come one page at a time over the server cursor, by rule and by session', async () => {
  const { api, log } = client();
  for (const group of /** @type {const} */ (['rule', 'session'])) {
    const keys = [];
    let page = await api.search(WIDE, group);
    if (group === 'rule') assert.ok(page.next && page.groups.length === 8 && page.total > 8, 'the first page of rules is a page');
    for (;;) {
      keys.push(...page.groups.map((g) => g.key));
      if (!page.next) break;
      page = await api.search(WIDE, group, { cursor: page.next });
    }
    assert.equal(keys.length, new Set(keys).size, `${group}: no group twice`);
    assert.equal(keys.length, page.total);
  }
  assert.match(log.find((l) => l.url.includes('cursor='))?.url ?? '', /\/api\/v1\/search\?q=.*&group=(rule|session)&limit=8&cursor=8/);
});

test('palette data: rules, sessions, recent commands, compact entries and the synonym table', async () => {
  const p = await client().api.paletteData();
  assert.ok(p.rules.length > 10 && p.sessions.length > 0 && p.entries.length > 0 && p.synonyms.k8s);
  assert.ok(p.recent.length <= 10 && new Set(p.recent.map((r) => r.cmd)).size === p.recent.length);
  assert.ok(p.sessions[0].host && p.sessions[0].cwd);
});

test('live events: decisions arrive on the clock, other events are not decisions, listening can stop', () => {
  const api = createFakeApi();
  const seen = /** @type {string[]} */ ([]);
  const stop = api.watch((e) => e.type === 'entry' && seen.push(e.entry.id));
  clock.tick(9000);
  assert.equal(seen.length, 2);
  stop();
  clock.tick(9000);
  assert.equal(seen.length, 2);
});

test('errors: the contract error becomes a plain sentence, 404 is an answer, every call carries the session key', async () => {
  assert.equal(errorText('presence_denied', 'x'), 'The system prompt was not confirmed. Nothing was changed.');
  assert.equal(errorText('bad_request', 'Field x is wrong.'), 'Field x is wrong.');
  assert.equal(errorText('bad_request', ''), 'The server could not do that.');
  const failing = createHttpApi({ fetch: async () => new Response(JSON.stringify({ error: { code: 'unauthorized', message: 'no' } }), { status: 401 }), csrf: () => '', now: () => 0 });
  await assert.rejects(failing.session(), (e) => e instanceof ApiError && e.status === 401 && e.code === 'unauthorized' && /session ended/.test(e.message));
  const { api, log } = client();
  await api.sessionDetail('nope');
  await api.setChanges(true);
  assert.deepEqual(log.map((c) => [c.method, c.token]).slice(-2), [['GET', 'tok'], ['POST', 'tok']]);
  assert.equal(fill('/api/v1/x/{id}', { id: 'a/b' }), '/api/v1/x/a%2Fb');
});

test('adapters: a deferred decision reads as an ask, a session is live for ten minutes, a release names its scope, who decided', () => {
  const wire = { id: 'e', time: new Date(0).toISOString(), session: 's', event: 'pre', tool: 'Bash', verdict: /** @type {const} */ ('defer'), rule: 'r', monitored: false, reason: '', input_sha256: '', preview: '', shape: 'ls -la', host: 'h', project: '', tainted: false, approval: '', confirmed_by: '', tool_use: '' };
  const e = entryOf(wire);
  assert.deepEqual([e.verdict, e.deferred, e.cmd], ['ask', true, 'ls -la']);
  assert.deepEqual([e, { ...e, verdict: /** @type {const} */ ('allow'), approval: 'l-1' }, { ...e, approval: 'r-3' }, { ...e, approval: 'a-9' }, { ...e, monitored: true }, { ...e, verdict: /** @type {const} */ ('deny') }, { ...e, decidedBy: /** @type {const} */ ('tool_class') }].map(decidedBy), ['asked', 'learned', 'release', 'approval', 'monitor', 'rule', 'tool_class']);
  const row = { id: 's', first: new Date(0).toISOString(), last: new Date(0).toISOString(), calls: 3, allow: 1, ask: 1, deny: 1, tainted: false, projects: ['~/p'], hosts: ['h'] };
  assert.equal(sessionOf(row, 9 * 60000).live, true);
  assert.equal(sessionOf(row, 11 * 60000).live, false);
  const r = releaseOf({ id: 'r-1', kind: 'release', scope: { kind: 'dir', value: '~/p' }, shape: '', project: '', created: new Date(0).toISOString(), expires: new Date(1000).toISOString(), seconds_left: 1, active: true, in_force: true, suggestion: '', release: { scope: 'session', dir: '', session: 's-1', subagents: false } });
  assert.deepEqual([r.title, r.createdAt, r.expiresAt], ['session s-1', 0, 1000]);
});
