/**
 * Answers that the contract has no route for as such, put together from the routes it has: the explanation of an
 * event (event detail plus a dry run), the session lanes (sessions plus their events), search (rules plus activity)
 * and the data the command palette ranks.
 */
import { DECISION_EVENT, entryOf, releaseOf, runningRelease } from './contract.js';

/** @typedef {{ get: (path: string) => Promise<any>, post: (path: string, body?: unknown) => Promise<any>, now: () => number, sessions: () => Promise<readonly import('./types.js').Session[]>, approvals: () => Promise<readonly import('./types.js').WireApproval[]> }} Run */

const V1 = '/api/v1';
const LANE_SESSIONS = 8;
const LANE_TICKS = 400;
/** Groups per page of a search; the cursor of the next page is the offset after them. */
export const SEARCH_GROUPS = 8;
const GROUP_EXAMPLES = 3;
const SESSION_EXAMPLES = 4;
const PALETTE_ENTRIES = 200;
const RECENT_COMMANDS = 80;
const RECENT_SHOWN = 10;
const MIN_TERM = 2;

/** Words that mean the same in a search. Owned by the page, not by the server. */
export const SYNONYMS = Object.freeze({
  kubernetes: ['kubectl', 'k8s', 'kubeconfig'], k8s: ['kubectl', 'kubernetes'], secrets: ['secret', 'credentials', 'env', 'ssh'],
  credentials: ['secrets', 'aws', 'ssh'], force: ['force', 'push', 'reset'], delete: ['rm', 'delete', 'drop'],
  install: ['pnpm', 'npm', 'pkg'], deploy: ['deploy', 'prod'],
});

/**
 * @param {Run} run
 * @param {import('./api.js').Api} api
 * @param {string | import('./types.js').Entry} subject
 * @param {(e: unknown) => null} missing
 * @returns {Promise<import('./types.js').Explanation | null>}
 */
export async function composeExplain(run, api, subject, missing) {
  const id = typeof subject === 'string' ? subject : subject.id;
  const detail = await run.get(`${V1}/activity/${encodeURIComponent(id)}`).catch(missing);
  const entry = detail ? entryOf(detail.event) : typeof subject === 'object' ? subject : null;
  if (!entry) return null;
  const evaluation = entry.cmd ? await api.evaluate(entry.cmd).catch(() => null) : null;
  return { entry, session: null, evaluation, ...explainFields(detail?.explain) };
}

/** @param {any} x The `explain` member of an event detail, absent for an entry the log does not hold. */
function explainFields(x = {}) {
  return { ruleSummary: x.rule_summary ?? '', reasonText: x.reason_text ?? '', ranAfterAsk: x.ran_after_ask ?? null, approval: x.approval ?? null, related: (x.related ?? []).map(entryOf) };
}

/**
 * @param {Run} run
 * @param {number} rangeMs
 * @returns {Promise<import('./types.js').LaneSession[]>}
 */
export async function composeLanes(run, rangeMs) {
  const from = run.now() - rangeMs;
  const [sessions, approvals] = await Promise.all([run.sessions(), run.approvals()]);
  const shown = sessions.filter((s) => s.last >= from).slice(0, LANE_SESSIONS);
  const since = encodeURIComponent(new Date(from).toISOString());
  const pages = await Promise.all(shown.map((s) => run.get(`${V1}/activity?event=${DECISION_EVENT}&session=${encodeURIComponent(s.id)}&since=${since}&limit=${LANE_TICKS}`)));
  return shown.map((session, i) => ({
    session,
    taintAt: session.taintAt,
    ticks: pages[i].items.map(entryOf).filter((/** @type {import('./types.js').Entry} */ t) => t.ts >= from).map((/** @type {import('./types.js').Entry} */ t) => ({ id: t.id, ts: t.ts, verdict: t.verdict, cmd: t.cmd, outcome: t.outcome })),
    releases: approvals.filter((a) => runningRelease(a) && (a.release?.session === session.id || session.projects.includes(a.release?.dir ?? '\u0000')) && Date.parse(a.expires) > from).map((a) => {
      const r = releaseOf(a);
      return { id: r.id, title: r.title, from: Math.max(r.createdAt, from), to: Math.min(r.expiresAt, run.now()) };
    }),
  }));
}

/** @param {string} text @returns {string[]} */
const terms = (text) => text.toLowerCase().split(/[^a-z0-9._-]+/).filter((t) => t.length >= MIN_TERM);

/** @param {string | undefined} cursor @returns {number} The offset a cursor names; a cursor that is not a number starts over. */
const offsetOf = (cursor) => Math.max(0, Number.parseInt(cursor ?? '', 10) || 0);

/**
 * One page of the groups of a search. The cursor is the offset after the groups already shown, so a page only reads the
 * examples of its own groups.
 * @param {Run & { rows: number, since: number }} ctx
 * @param {string} q
 * @param {'rule' | 'session'} group
 * @param {{ cursor?: string }} [page]
 * @returns {Promise<import('./types.js').SearchResult>}
 */
export async function composeSearch(ctx, q, group, page = {}) {
  const given = terms(q);
  if (!given.length) return { rules: 0, entries: 0, groups: [], next: '', total: 0 };
  /** @type {Map<string, string>} */
  const via = new Map();
  const all = [...given];
  for (const t of given) for (const x of /** @type {Record<string, string[]>} */ (SYNONYMS)[t] ?? []) if (!all.includes(x)) { all.push(x); via.set(x, t); }
  const { rules } = await ctx.get(`${V1}/rules`);
  const ranked = rules.map((/** @type {any} */ r) => {
    const hay = `${r.id} ${r.summary} ${r.pack}`.toLowerCase();
    const found = all.filter((t) => hay.includes(t));
    return { r, score: found.reduce((n, t) => n + (via.has(t) ? 1 : 2), 0), why: found.map((t) => (via.has(t) ? `"${t}" via synonym of "${via.get(t)}"` : `"${t}"`)) };
  }).filter((/** @type {any} */ x) => x.score > 0).sort((/** @type {any} */ a, /** @type {any} */ b) => b.score - a.score);
  const at = offsetOf(page.cursor);
  return group === 'rule' ? byRule(ctx, ranked, at) : bySession(ctx, all, ranked.length, at);
}

/** @param {number} at @param {number} total @returns {string} The cursor of the page after the one at `at`, empty at the end. */
const nextOf = (at, total) => (at + SEARCH_GROUPS < total ? String(at + SEARCH_GROUPS) : '');

/** @param {Run & { since: number }} ctx @param {any[]} ranked @param {number} at */
async function byRule(ctx, ranked, at) {
  const top = ranked.slice(at, at + SEARCH_GROUPS);
  const pages = await Promise.all(top.map((x) => ctx.get(`${V1}/activity?event=${DECISION_EVENT}&rule=${encodeURIComponent(x.r.id)}&limit=${GROUP_EXAMPLES}`)));
  const groups = top.map((x, i) => ({ key: x.r.id, rule: { id: x.r.id, verdict: x.r.verdict, source: x.r.source, summary: x.r.summary }, session: null, why: `Matched ${x.why.slice(0, GROUP_EXAMPLES).join(', ')} in rule text. ${x.r.summary}`, count: pages[i].total, entries: pages[i].items.map(entryOf) }));
  return { rules: ranked.length, entries: groups.reduce((n, g) => n + g.count, 0), groups, next: nextOf(at, ranked.length), total: ranked.length };
}

/** @param {Run & { rows: number }} ctx @param {string[]} all @param {number} ruleCount @param {number} at */
async function bySession(ctx, all, ruleCount, at) {
  const found = (await Promise.all(all.slice(0, GROUP_EXAMPLES + 1).map((t) => ctx.get(`${V1}/activity?event=${DECISION_EVENT}&q=${encodeURIComponent(t)}&limit=${ctx.rows}`)))).flatMap((r) => r.items.map(entryOf));
  const unique = [...new Map(found.map((e) => [e.id, e])).values()].sort((a, b) => b.ts - a.ts);
  const sessions = await ctx.sessions();
  const matching = sessions.map((session) => {
    const mine = unique.filter((e) => e.session === session.id);
    return { key: session.id, rule: null, session, why: '', count: mine.length, entries: mine.slice(0, SESSION_EXAMPLES) };
  }).filter((g) => g.count > 0);
  const groups = matching.slice(at, at + SEARCH_GROUPS);
  return { rules: ruleCount, entries: groups.reduce((n, g) => n + g.count, 0), groups, next: nextOf(at, matching.length), total: matching.length };
}

/** @param {Run} run @returns {Promise<import('./types.js').PaletteData>} */
export async function composePalette(run) {
  const [{ rules }, sessions, activity] = await Promise.all([run.get(`${V1}/rules`), run.sessions(), run.get(`${V1}/activity?event=${DECISION_EVENT}&limit=${PALETTE_ENTRIES}`)]);
  /** @type {import('./types.js').Entry[]} */
  const entries = activity.items.map(entryOf);
  const recent = [...new Map(entries.slice(0, RECENT_COMMANDS).map((/** @type {import('./types.js').Entry} */ e) => [e.cmd, { id: e.id, cmd: e.cmd, verdict: e.verdict }])).values()].slice(0, RECENT_SHOWN);
  return {
    rules: rules.map((/** @type {any} */ r) => ({ id: r.id, verdict: r.verdict, source: r.source, summary: r.summary, tags: [r.pack] })),
    sessions: sessions.map((s) => ({ id: s.id, host: s.hosts[0] ?? '', cwd: s.projects[0] ?? '' })),
    recent,
    entries: entries.map(({ cmd, rule, session }) => ({ cmd, rule, session })),
    synonyms: SYNONYMS,
  };
}

