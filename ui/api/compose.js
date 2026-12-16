/**
 * Answers that the contract has no route for as such, put together from the routes it has: the explanation of an
 * event (event detail plus a dry run), the session lanes (sessions plus their events) and the data the command
 * palette ranks.
 */
import { DECISION_EVENT, entryOf, releaseOf, runningRelease } from './contract.js';

/** @typedef {{ get: (path: string) => Promise<any>, post: (path: string, body?: unknown) => Promise<any>, now: () => number, sessions: () => Promise<readonly import('./types.js').Session[]>, approvals: () => Promise<readonly import('./types.js').WireApproval[]> }} Run */

const V1 = '/api/v1';
const LANE_SESSIONS = 8;
const LANE_TICKS = 400;
const PALETTE_ENTRIES = 200;
const RECENT_COMMANDS = 80;
const RECENT_SHOWN = 10;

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

/** @param {Run} run @returns {Promise<import('./types.js').PaletteData>} */
export async function composePalette(run) {
  const [{ rules }, sessions, activity, { synonyms }] = await Promise.all([run.get(`${V1}/rules`), run.sessions(), run.get(`${V1}/activity?event=${DECISION_EVENT}&limit=${PALETTE_ENTRIES}`), run.get(`${V1}/search/synonyms`)]);
  /** @type {import('./types.js').Entry[]} */
  const entries = activity.items.map(entryOf);
  const recent = [...new Map(entries.slice(0, RECENT_COMMANDS).map((/** @type {import('./types.js').Entry} */ e) => [e.cmd, { id: e.id, cmd: e.cmd, verdict: e.verdict }])).values()].slice(0, RECENT_SHOWN);
  return {
    rules: rules.map((/** @type {any} */ r) => ({ id: r.id, verdict: r.verdict, source: r.source, summary: r.summary, tags: [r.pack] })),
    sessions: sessions.map((s) => ({ id: s.id, host: s.hosts[0] ?? '', cwd: s.projects[0] ?? '' })),
    recent,
    entries: entries.map(({ cmd, rule, session }) => ({ cmd, rule, session })),
    synonyms,
  };
}

