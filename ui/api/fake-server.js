/**
 * The fake dashboard server: answers the routes of the contract with deterministic data, as `fetch` and as a server
 * event source, so the whole UI and its tests run without a server. Every answer has the wire shape of the schema.
 */
import { clock } from '../lib/clock.js';
import { RULES, evaluate, wireRuleDetail } from './fake-rules.js';
import { wireChecks, wireNeeds } from './fake-needs.js';
import { requestLang, textIn, whyText } from './fake-text.js';
import { FAKE_VERSION } from './fake-data.js';
import { buildWorld } from './fake-world.js';
import { createHttpApi } from './api.js';

const LIVE_EVENT_MS = 4200;
const IDLE_SECONDS = 1800;
const GRACE_MS = 5 * 60000;
const DAY = 86400000;
const TOP = 4;
const DEFAULT_LIMIT = 50;
const MAX_EVENTS = 200;
/** The fake export holds at most this many rows, so the page can show what it says when the server's cap cuts rows off. */
const EXPORT_CAP = 2000;
const SEARCH_EXAMPLES = 3;
const SEARCH_PAGE = 8;
/** Filter parameter to the value of an event it is compared with; the server counts `confirmed_by` as `none` when nobody confirmed. */
const FACET_VALUES = Object.freeze(/** @type {Record<string, (e: WireEvent) => string>} */ ({
  verdict: (e) => e.verdict, tool: (e) => e.tool, rule: (e) => e.rule, project: (e) => e.project, session: (e) => e.session, decided_by: (e) => e.decided_by,
  agent: (e) => e.host, confirmed_by: (e) => e.confirmed_by || 'none',
}));

/** @param {unknown} body @param {number} [status] */
const json = (body, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'content-type': 'application/json' } });
/** @param {number} status @param {string} code @param {string} message */
const fail = (status, code, message) => json({ error: { code, message } }, status);

/** @typedef {import('./types.js').WireEvent} WireEvent */
/** @typedef {{ q: URLSearchParams, body: any, m: RegExpExecArray, lang: import('./fake-text.js').Lang }} Req */

/** @param {readonly WireEvent[]} rows @param {(e: WireEvent) => string} key @returns {{ value: string, count: number }[]} */
function counts(rows, key) {
  /** @type {Map<string, number>} */
  const m = new Map();
  for (const e of rows) m.set(key(e), (m.get(key(e)) ?? 0) + 1);
  return [...m].sort((a, b) => b[1] - a[1]).map(([value, count]) => ({ value, count }));
}

/** @param {readonly WireEvent[]} rows @returns {{ time: string, allow: number, ask: number, deny: number }[]} Decisions per hour, oldest first. */
function hourly(rows) {
  /** @type {Map<string, { time: string, allow: number, ask: number, deny: number }>} */
  const byHour = new Map();
  for (const e of rows) {
    const time = `${e.time.slice(0, 13)}:00:00Z`;
    const h = byHour.get(time) ?? { time, allow: 0, ask: 0, deny: 0 };
    if (e.verdict === 'allow' || e.verdict === 'ask' || e.verdict === 'deny') h[e.verdict] += 1;
    byHour.set(time, h);
  }
  return [...byHour.values()].sort((a, b) => a.time.localeCompare(b.time));
}

/** @param {readonly WireEvent[]} r */
function totals(r) {
  const n = (/** @type {string} */ v) => r.filter((e) => e.verdict === v).length;
  return { calls: r.length, allow: n('allow'), ask: n('ask'), deny: n('deny'), monitored: r.filter((e) => e.monitored).length, ask_rate: r.length ? n('ask') / r.length : 0 };
}

class FakeServer {
  world = buildWorld(clock().now());
  state = { armed: false, graceUntil: 0, dismissed: new Set(/** @type {string[]} */ ([])), applied: new Set(/** @type {string[]} */ ([])), snoozed: new Set(/** @type {string[]} */ ([])) };
  /** @type {Set<(type: string, data: unknown) => void>} */ listeners = new Set();
  #grace;
  /** @type {readonly [string, RegExp, (r: Req) => Response, boolean][]} method, path, handler, whether it is a write */
  #routes;

  /** @param {boolean} grace */
  constructor(grace) {
    this.#grace = grace;
    this.#routes = [
      ['GET', /^\/api\/v1\/session$/, () => json(this.#session()), false],
      ['POST', /^\/api\/v1\/session\/changes$/, ({ body }) => this.#arm(Boolean(body.enabled)), false],
      ['GET', /^\/api\/v1\/overview$/, ({ q }) => json(this.#overview(Number(q.get('days') ?? 1))), false],
      ['GET', /^\/api\/v1\/health$/, ({ lang }) => json(this.#health(lang)), false],
      ['GET', /^\/api\/v1\/approvals$/, () => json({ items: this.world.approvals, history: this.world.history }), false],
      ['GET', /^\/api\/v1\/needs-you$/, ({ lang }) => json(this.#needsBody(lang)), false],
      ['POST', /^\/api\/v1\/needs-you\/([^/]+)\/later$/, ({ m, lang }) => { this.state.snoozed.add(decodeURIComponent(m[1])); return json(this.#needsBody(lang)); }, false],
      ['GET', /^\/api\/v1\/learn$/, ({ lang }) => json(this.#learn(lang)), false],
      ['POST', /^\/api\/v1\/learn\/([^/]+)\/apply$/, ({ m }) => this.#apply(decodeURIComponent(m[1])), true],
      ['POST', /^\/api\/v1\/learn\/([^/]+)\/dismiss$/, ({ m, lang }) => { this.state.dismissed.add(decodeURIComponent(m[1])); return json(this.#learn(lang)); }, true],
      ['GET', /^\/api\/v1\/activity$/, ({ q }) => json(this.#activity(q)), false],
      ['GET', /^\/api\/v1\/activity\/export$/, ({ q }) => this.#export(q), false],
      ['GET', /^\/api\/v1\/activity\/([^/]+)$/, ({ m, lang }) => this.#event(decodeURIComponent(m[1]), lang), false],
      ['GET', /^\/api\/v1\/sessions$/, ({ q }) => json(this.#sessions(q)), false],
      ['GET', /^\/api\/v1\/search$/, ({ q }) => json(this.#search(q)), false],
      ['GET', /^\/api\/v1\/sessions\/([^/]+)$/, ({ m }) => this.#sessionDetail(decodeURIComponent(m[1])), false],
      ['GET', /^\/api\/v1\/rules$/, () => json({ rules: this.world.rules, packs: [], policy: { path: '~/.config/zaslon/policy.yml', exists: true, hash: 'abcdef', pinned: null } }), false],
      ['GET', /^\/api\/v1\/rules\/([^/]+)$/, ({ m }) => { const r = RULES.find((x) => x.id === decodeURIComponent(m[1])); return r ? json(wireRuleDetail(r)) : json({ error: { code: 'not_found', message: 'No such rule.' } }, 404); }, false],
      ['POST', /^\/api\/v1\/rules\/try$/, ({ body }) => json(this.#tried(String(body.command ?? ''))), false],
    ];
  }

  #now() {
    return clock().now();
  }

  #index() {
    return { state: /** @type {const} */ ('ready'), entries: this.world.events.length, indexed_until: new Date(this.#now()).toISOString(), chain_ok: true, message: '' };
  }

  #graceExpires() {
    return this.state.graceUntil > this.#now() ? new Date(this.state.graceUntil).toISOString() : null;
  }

  #session() {
    const on = this.state.armed;
    return { version: FAKE_VERSION, api: 1, read_only: !on, changes_enabled: on, grace_expires: this.#graceExpires(), started: new Date(this.#now() - 600000).toISOString(), idle_timeout_seconds: IDLE_SECONDS, index: this.#index(), origin: 'http://127.0.0.1:49152' };
  }

  /** @param {boolean} on */
  #arm(on) {
    this.state.armed = on;
    if (!on) this.state.graceUntil = 0;
    return json(this.#session());
  }

  /** @param {import('./fake-text.js').Lang} lang */
  #health(lang) {
    const checks = wireChecks(lang);
    const n = (/** @type {string} */ s) => checks.filter((c) => c.status === s).length;
    return { checks, summary: { ok: n('ok'), warn: n('warn'), fail: n('fail') }, latency: { samples: 600, p50_ms: 3.4, p95_ms: 8.9, series: [] }, version: FAKE_VERSION, zaslon_version: FAKE_VERSION, index: this.#index(), chain: { ok: true, entries: this.world.events.length, problem: '' } };
  }

  /** @param {import('./fake-text.js').Lang} lang */
  #needs(lang) {
    return wireNeeds(this.#now(), this.world.suggestions, this.world.approvals, lang).filter((n) => !this.state.snoozed.has(n.id) && !(n.ref.type === 'suggestion' && (this.state.dismissed.has(n.ref.id) || this.state.applied.has(n.ref.id))));
  }

  /** @param {import('./fake-text.js').Lang} lang */
  #needsBody(lang) {
    return { items: this.#needs(lang), snoozed: this.state.snoozed.size };
  }

  /** @param {import('./fake-text.js').Lang} lang */
  #learn(lang) {
    return { suggestions: this.world.suggestions.filter((s) => !this.state.dismissed.has(s.id) && !this.state.applied.has(s.id)).map((s) => ({ ...s, why_suggested: { ...s.why_suggested, text: whyText(lang, s) } })), dismissed: [], approvals: this.world.approvals.filter((a) => a.kind !== 'release'), held_back: [] };
  }

  /** @param {string} id */
  #apply(id) {
    this.state.applied.add(id);
    this.state.graceUntil = this.#grace ? this.#now() + GRACE_MS : 0;
    return json({ approval: this.world.approvals[0], grace_expires: this.#graceExpires() });
  }

  /** @param {URLSearchParams} q @param {string} [skip] */
  #filtered(q, skip) {
    const since = q.get('since') ? Date.parse(/** @type {string} */ (q.get('since'))) : 0;
    const text = (q.get('q') ?? '').toLowerCase();
    return this.world.events.filter((e) => Date.parse(e.time) >= since && (!q.get('event') || e.event === q.get('event')) && (!text || `${e.preview} ${e.shape} ${e.rule}`.toLowerCase().includes(text))
      && Object.entries(FACET_VALUES).every(([f, value]) => f === skip || !q.get(f) || value(e) === q.get(f)));
  }

  /** @param {URLSearchParams} q */
  #activity(q) {
    const rows = this.#filtered(q);
    const limit = Number(q.get('limit') ?? DEFAULT_LIMIT);
    const at = Number(q.get('cursor') || 0);
    const facet = (/** @type {string} */ f, /** @type {(e: WireEvent) => string} */ key) => counts(this.#filtered(q, f), key);
    return { items: rows.slice(at, at + limit), next_cursor: at + limit < rows.length ? String(at + limit) : '', total: rows.length, facets: { verdict: facet('verdict', (e) => e.verdict), tool: facet('tool', (e) => e.tool), rule: facet('rule', (e) => e.rule), project: facet('project', (e) => e.project), event: counts(this.#filtered(q, 'event'), (e) => e.event), decided_by: facet('decided_by', (e) => e.decided_by), agent: facet('agent', FACET_VALUES.agent), subagent: [], session: facet('session', FACET_VALUES.session), confirmed_by: facet('confirmed_by', FACET_VALUES.confirmed_by) }, index: this.#index(), series: hourly(rows) };
  }

  /** @param {URLSearchParams} q A page of sessions, newest first; the cursor is the offset after the page. */
  #sessions(q) {
    const all = [...this.world.sessions].sort((a, b) => b.last.localeCompare(a.last));
    const limit = Number(q.get('limit') ?? DEFAULT_LIMIT);
    const at = Number(q.get('cursor') || 0);
    return { items: all.slice(at, at + limit), next_cursor: at + limit < all.length ? String(at + limit) : '', total: all.length };
  }

  /** @param {URLSearchParams} q Every row the filters select, newest first, cut at the cap. */
  #export(q) {
    const rows = this.#filtered(q);
    const held = rows.slice(0, EXPORT_CAP);
    const csv = q.get('format') === 'csv';
    if (!csv && q.get('format') && q.get('format') !== 'jsonl') return fail(400, 'bad_request', 'format is jsonl or csv');
    const cell = (/** @type {string} */ v) => `"${v.replaceAll('"', '""')}"`;
    const body = csv ? `${['id', 'time', 'session', 'tool', 'verdict', 'rule', 'preview'].join(',')}\n${held.map((e) => [e.id, e.time, e.session, e.tool, e.verdict, e.rule, e.preview].map(cell).join(',')).join('\n')}\n` : held.map((e) => JSON.stringify(e)).join('\n') + (held.length ? '\n' : '');
    return new Response(body, { status: 200, headers: { 'content-type': csv ? 'text/csv; charset=utf-8' : 'application/x-ndjson', 'x-zaslon-export-total': String(rows.length), 'x-zaslon-export-rows': String(held.length), 'x-zaslon-export-truncated': String(rows.length > held.length) } });
  }

  /** @param {URLSearchParams} q One page of groups, by rule or by session; the cursor is the offset after the page. */
  #search(q) {
    const text = (q.get('q') ?? '').trim().toLowerCase();
    const bySession = q.get('group') === 'session';
    const hits = text ? this.world.events.filter((e) => e.event === 'pre' && `${e.preview} ${e.shape} ${e.rule}`.toLowerCase().includes(text)) : [];
    const keyOf = (/** @type {WireEvent} */ e) => (bySession ? e.session : e.rule);
    const groups = counts(hits.filter((e) => keyOf(e)), keyOf).map(({ value, count }) => ({ kind: bySession ? 'session' : 'rule', key: value, count, items: hits.filter((e) => keyOf(e) === value).slice(0, SEARCH_EXAMPLES) }));
    const limit = Number(q.get('limit') ?? SEARCH_PAGE);
    const at = Number(q.get('cursor') || 0);
    return { query: q.get('q') ?? '', rules: [], shapes: [], reasons: [], sessions: [], groups: groups.slice(at, at + limit), next_cursor: at + limit < groups.length ? String(at + limit) : '', total_groups: groups.length };
  }

  /** @param {number} days */
  #overview(days) {
    const decisions = this.world.events.filter((e) => e.event === 'pre');
    const rows = decisions.filter((e) => Date.parse(e.time) >= this.#now() - days * DAY);
    const breakdown = (/** @type {string} */ dimension, /** @type {(e: WireEvent) => string} */ key) => {
      const all = counts(rows, key);
      const top = all.slice(0, TOP).map((c) => ({ key: c.value, count: c.count, share: c.count / rows.length, other: false }));
      const rest = all.slice(TOP).reduce((n, c) => n + c.count, 0);
      return { dimension, total: rows.length, buckets: rest ? [...top, { key: 'other', count: rest, share: rest / rows.length, other: true }] : top };
    };
    const span = Math.max(days, 7);
    const series = Array.from({ length: span }, (_, i) => {
      const from = this.#now() - (span - i) * DAY;
      const t = totals(decisions.filter((e) => Date.parse(e.time) >= from && Date.parse(e.time) < from + DAY));
      return { day: new Date(from + DAY).toISOString().slice(0, 10), allow: t.allow, ask: t.ask, deny: t.deny };
    });
    return { since: new Date(this.#now() - days * DAY).toISOString(), until: new Date(this.#now()).toISOString(), days, totals: totals(rows), previous: totals([]), series, breakdowns: { rules: breakdown('rule', (e) => e.rule), tools: breakdown('tool', (e) => e.tool), projects: breakdown('project', (e) => e.project), verdicts: breakdown('verdict', (e) => e.verdict), decided_by: breakdown('decided_by', (e) => e.decided_by) }, sessions: this.world.sessions.length, tainted_sessions: this.world.sessions.filter((s) => s.tainted && Date.parse(s.last) > this.#now() - 3600000).length, chain: { ok: true, entries: this.world.events.length }, index: this.#index() };
  }

  /** @param {string} id @param {import('./fake-text.js').Lang} lang */
  #event(id, lang) {
    const e = this.world.events.find((x) => x.id === id);
    if (!e) return fail(404, 'not_found', 'No such event.');
    const ranAfterAsk = e.verdict === 'ask' && !e.approval && !e.monitored ? e.id.length % 3 !== 0 : null;
    return json({ event: e, explain: { rule: e.rule, rule_summary: evaluate(e.preview).rule.desc, reason: e.reason, reason_text: textIn(lang)(e.approval ? 'explain.decided_approval' : 'explain.decided', { rule: e.rule, approval: e.approval }), ran_after_ask: ranAfterAsk, approval: this.world.approvals.find((a) => a.id === e.approval) ?? null, related: [] } });
  }

  /** @param {string} id */
  #sessionDetail(id) {
    const s = this.world.sessions.find((x) => x.id === id);
    if (!s) return fail(404, 'not_found', 'No such session.');
    const events = this.world.events.filter((e) => e.session === id);
    const lanes = counts(events, (e) => e.tool).map((c) => ({ tool: c.value, count: c.count, deny: events.filter((e) => e.tool === c.value && e.verdict === 'deny').length, ask: events.filter((e) => e.tool === c.value && e.verdict === 'ask').length }));
    return json({ session: s, lanes, events: events.slice(0, MAX_EVENTS), truncated: events.length > MAX_EVENTS });
  }

  /** @param {string} cmd */
  #tried(cmd) {
    const ev = evaluate(cmd);
    const layers = ev.hits.map((h, i) => ({ name: h.layer, verdict: h.verdict, rule: h.id, decided: i === 0 }));
    return { verdict: ev.rule.verdict, rule: ev.hits.length ? ev.rule.id : '', reason: ev.hits.length ? 'rule' : 'default', message: ev.rule.desc, current_verdict: ev.rule.verdict, current_rule: ev.rule.id, changed: false, matched_span: ev.span, layers };
  }

  /**
   * @param {string} method
   * @param {URL} url
   * @param {any} body
   * @param {boolean} hasToken
   */
  handle(method, url, body, hasToken) {
    const hit = this.#routes.map(([mth, re, handler, write]) => ({ mth, m: re.exec(url.pathname), handler, write })).find((r) => r.mth === method && r.m);
    if (!hit?.m) return fail(404, 'not_found', 'No such route.');
    if (method !== 'GET' && !hasToken) return fail(403, 'csrf', 'Missing token.');
    if (hit.write && !this.state.armed) return fail(403, 'read_only', 'Changes are not enabled.');
    return hit.handler({ q: url.searchParams, body, m: hit.m, lang: requestLang(url.searchParams) });
  }

  emitEntry() {
    const e = this.world.next();
    e.time = new Date(this.#now()).toISOString();
    this.world.events.unshift(e);
    this.listeners.forEach((fn) => fn('audit', { event: e }));
    return e;
  }

  eventSource() {
    /** @type {Map<string, (e: { data: string }) => void>} */
    const handlers = new Map();
    const fn = (/** @type {string} */ type, /** @type {unknown} */ data) => handlers.get(type)?.({ data: JSON.stringify(data) });
    this.listeners.add(fn);
    return { addEventListener: (/** @type {string} */ t, /** @type {(e: { data: string }) => void} */ h) => void handlers.set(t, h), close: () => void this.listeners.delete(fn) };
  }
}

/**
 * @param {{ live?: boolean, grace?: boolean }} [options]
 */
export function createFakeServer({ live = true, grace = true } = {}) {
  const server = new FakeServer(grace);
  if (live) clock().setInterval(() => server.emitEntry(), LIVE_EVENT_MS);
  /** @type {typeof fetch} */
  const fakeFetch = async (input, init) => {
    const body = init?.body ? JSON.parse(String(init.body)) : {};
    const token = Boolean(/** @type {Record<string, string>} */ (init?.headers ?? {})['X-Zaslon-CSRF']);
    return server.handle(init?.method ?? 'GET', new URL(String(input), 'http://127.0.0.1'), body, token);
  };
  return { fetch: fakeFetch, eventSource: () => server.eventSource(), emitEntry: () => server.emitEntry(), world: server.world, state: server.state };
}

/**
 * The page-facing API on top of the fake server.
 * @param {Parameters<typeof createFakeServer>[0]} [options]
 */
export function createFakeApi(options) {
  const server = createFakeServer(options);
  const api = createHttpApi({ fetch: server.fetch, csrf: () => 'fake', now: () => clock().now(), eventSource: server.eventSource });
  return Object.assign(api, { server, emitEntry: server.emitEntry });
}
