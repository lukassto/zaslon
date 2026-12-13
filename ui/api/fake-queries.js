/** Read queries of the fake server over the generated audit: audit facets, lanes, sessions and search. */
import { HOUR, MIN, RULES, SYNONYMS } from './fake-data.js';

/** @typedef {import('./types.js').Entry} Entry */

/** Facet id to the value of an entry. The page owns labels; the server owns values. */
export const FACET_VALUES = Object.freeze({
  verdict: (/** @type {Entry} */ e) => e.verdict,
  by: (/** @type {Entry} */ e) => e.by,
  agent: (/** @type {Entry} */ e) => e.agent,
  sub: (/** @type {Entry} */ e) => e.sub,
  session: (/** @type {Entry} */ e) => e.session,
  tool: (/** @type {Entry} */ e) => e.tool,
  rule: (/** @type {Entry} */ e) => e.rule,
  via: (/** @type {Entry} */ e) => e.confirmedBy ?? 'none',
});

/**
 * @param {Entry} e
 * @param {import('./types.js').AuditQuery} query
 * @param {number} now
 * @param {string} [skip] Facet to leave out, so its own counts ignore its own selection.
 */
function matches(e, query, now, skip) {
  if (e.ts < now - query.rangeMs) return false;
  if (query.q && !`${e.cmd} ${e.rule} ${e.session}`.toLowerCase().includes(query.q.toLowerCase())) return false;
  return Object.entries(FACET_VALUES).every(([facet, value]) => {
    const wanted = query.filters?.[facet] ?? [];
    return facet === skip || wanted.length === 0 || wanted.includes(value(e));
  });
}

/**
 * @param {readonly Entry[]} entries Newest first.
 * @param {import('./types.js').AuditQuery} query
 * @param {number} now
 * @returns {import('./types.js').AuditResult}
 */
export function auditOf(entries, query, now) {
  const rows = entries.filter((e) => matches(e, query, now));
  /** @type {Record<string, Record<string, number>>} */
  const facets = {};
  for (const [facet, value] of Object.entries(FACET_VALUES)) {
    facets[facet] = {};
    for (const e of entries) if (matches(e, query, now, facet)) facets[facet][value(e)] = (facets[facet][value(e)] ?? 0) + 1;
  }
  const hours = Array.from({ length: 24 }, (_, i) => {
    const to = now - (23 - i) * HOUR;
    const inHour = rows.filter((e) => e.ts > to - HOUR && e.ts <= to);
    return { allow: inHour.filter((e) => e.verdict === 'allow').length, ask: inHour.filter((e) => e.verdict === 'ask').length, deny: inHour.filter((e) => e.verdict === 'deny').length };
  });
  return { rows: rows.slice(0, query.limit ?? rows.length), total: rows.length, facets, hours };
}

/** @param {readonly Entry[]} entries @param {string} id */
export function statsOf(entries, id) {
  const mine = entries.filter((e) => e.session === id);
  return { calls: mine.length, asks: mine.filter((e) => e.base === 'ask').length, denies: mine.filter((e) => e.verdict === 'deny').length };
}

/**
 * @param {{ entries: readonly Entry[], sessions: readonly import('./types.js').Session[], releases: readonly import('./types.js').Release[], rangeMs: number, now: number }} o
 * @returns {import('./types.js').LaneSession[]}
 */
export function lanesOf({ entries, sessions, releases, rangeMs, now }) {
  const from = now - rangeMs;
  return sessions.map((session) => ({
    session,
    ticks: entries.filter((e) => e.session === session.id && e.ts >= from).map(({ id, ts, verdict, outcome, sub, cmd }) => ({ id, ts, verdict, outcome, sub, cmd })),
    releases: releases.filter((r) => (r.title.includes(session.id) || r.title.includes(session.cwd)) && r.expiresAt > from).map((r) => ({ id: r.id, title: r.title, from: Math.max(r.createdAt, from), to: Math.min(r.expiresAt, now) })),
    taintAt: session.taint && session.started + 10 * MIN > from ? session.started + 40 * MIN : null,
  }));
}

/** @param {string} text */
const terms = (text) => text.toLowerCase().split(/[^a-z0-9._-]+/).filter((t) => t.length > 1);

/**
 * Rules first, then the audit rows those rules explain. The sentence says which words matched.
 * @param {readonly Entry[]} entries
 * @param {readonly import('./types.js').Session[]} sessions
 * @param {string} q
 * @param {'rule' | 'session'} group
 * @returns {import('./types.js').SearchResult}
 */
export function searchOf(entries, sessions, q, group) {
  const given = terms(q);
  if (!given.length) return { rules: 0, entries: 0, groups: [] };
  /** @type {Map<string, string>} */
  const via = new Map();
  const all = [...given];
  for (const t of given) for (const x of /** @type {Record<string, string[]>} */ (SYNONYMS)[t] ?? []) if (!all.includes(x)) { all.push(x); via.set(x, t); }
  const ranked = RULES.map((r) => {
    const hay = `${r.id} ${r.desc} ${r.tags.join(' ')} ${r.pattern}`.toLowerCase();
    const found = all.filter((t) => hay.includes(t));
    return { r, score: found.reduce((n, t) => n + (via.has(t) ? 1 : 2), 0), why: found.map((t) => (via.has(t) ? `"${t}" via synonym of "${via.get(t)}"` : `"${t}"`)) };
  }).filter((x) => x.score > 0).sort((a, b) => b.score - a.score);
  const ids = new Set(ranked.map((x) => x.r.id));
  const rows = entries.filter((e) => ids.has(e.rule) || all.some((t) => e.cmd.toLowerCase().includes(t)));
  const groups = group === 'rule'
    ? ranked.slice(0, 8).map((x) => ({ key: x.r.id, rule: { id: x.r.id, verdict: x.r.verdict, layer: x.r.layer, desc: x.r.desc, tags: x.r.tags }, session: null, why: `Matched ${x.why.slice(0, 3).join(', ')} in rule text. ${x.r.desc}`, ...slice(rows.filter((e) => e.rule === x.r.id), 3) }))
    : sessions.map((s) => ({ key: s.id, rule: null, session: { ...s, stats: statsOf(entries, s.id) }, why: '', ...slice(rows.filter((e) => e.session === s.id), 4) })).filter((g) => g.count > 0);
  return { rules: ranked.length, entries: rows.length, groups };
}

/** @param {Entry[]} list @param {number} n */
function slice(list, n) {
  return { count: list.length, entries: list.slice(0, n) };
}
