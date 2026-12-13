/**
 * Adapters from the wire shapes of the dashboard API contract to the view models the pages use. Everything the
 * pages derive from a wire field (who decided, whether a session is live, what a card offers) is decided here, once.
 */
import { formatAgo } from '../lib/format.js';
import { NEED_TEXT, kickerOf } from './need-text.js';

/** The audit event kind that holds a decision; `post` and the others are not decisions. */
export const DECISION_EVENT = 'pre';
/** A session with a call this recent counts as live. */
export const LIVE_WINDOW_MS = 10 * 60000;
const SECONDS = 1000;

/** @typedef {import('./types.js').WireEvent} WireEvent */
/** @typedef {import('./types.js').Entry} Entry */

/**
 * @param {WireEvent} e
 * @returns {Entry}
 */
export function entryOf(e) {
  return {
    id: e.id,
    ts: Date.parse(e.time),
    session: e.session,
    host: e.host,
    tool: e.tool,
    event: e.event,
    cmd: e.preview || e.shape,
    rule: e.rule,
    verdict: e.verdict === 'defer' || e.verdict === '' ? 'ask' : e.verdict,
    deferred: e.verdict === 'defer',
    monitored: e.monitored,
    tainted: e.tainted,
    project: e.project,
    approval: e.approval,
    confirmedBy: e.confirmed_by,
    reason: e.reason,
    toolUse: e.tool_use,
    inputHash: e.input_sha256,
    decidedBy: e.decided_by,
  };
}

/**
 * @param {import('./types.js').WireSession} s
 * @param {number} now
 * @returns {import('./types.js').Session}
 */
export function sessionOf(s, now) {
  const last = Date.parse(s.last);
  return { id: s.id, first: Date.parse(s.first), last, live: now - last < LIVE_WINDOW_MS, tainted: s.tainted, projects: s.projects, hosts: s.hosts, stats: { calls: s.calls, asks: s.ask, denies: s.deny } };
}

/**
 * What an approval is about. The server leaves `scope` empty for a release and names the place in `release`.
 * @param {import('./types.js').WireApproval} a
 * @returns {string}
 */
export function approvalTitle(a) {
  if (a.release) return a.release.scope === 'session' ? `session ${a.release.session}` : `directory ${a.release.dir}`;
  return a.shape || a.scope.value;
}

/**
 * @param {import('./types.js').WireApproval} a
 * @returns {import('./types.js').Release}
 */
export function releaseOf(a) {
  return { id: a.id, title: approvalTitle(a), createdAt: Date.parse(a.created), expiresAt: Date.parse(a.expires) };
}

/** @param {import('./types.js').WireApproval} a Whether it is a release that is running now. */
export const runningRelease = (a) => a.kind === 'release' && a.in_force;

/**
 * @param {unknown} rows
 * @returns {Record<string, number>} A server list of value and count as a map.
 */
export function countMap(rows) {
  return Object.fromEntries((/** @type {import('./types.js').WireCount[]} */ (rows ?? [])).map((c) => [c.value, c.count]));
}

/**
 * @param {import('./types.js').WireNeed} n
 * @param {{ suggestion?: import('./types.js').WireSuggestion, now: number }} extra
 * @returns {import('./types.js').Need}
 */
export function needOf(n, { suggestion, now }) {
  const text = NEED_TEXT[n.kind];
  const sample = suggestion?.shape;
  /** @type {[string, string][]} */
  const evidence = suggestion
    ? [['Allowed', `${suggestion.runs} times on ${suggestion.distinct_days} days`], ['Project', n.project || 'all projects'], ['Rule', suggestion.rule], ['Last seen', formatAgo(Date.parse(suggestion.last_seen), now)], ['Why suggested', suggestion.why_suggested.text]]
    : [['Detail', n.detail], ...(n.project ? [/** @type {[string, string]} */ (['Project', n.project])] : []), ['Raised', formatAgo(Date.parse(n.created), now)]];
  const offered = n.actions.filter((a) => a === 'approve' || a === 'dismiss' || a === 'later' || a === 'open');
  return {
    id: n.id,
    kind: n.kind,
    type: text.type,
    kicker: kickerOf(n),
    title: n.title,
    evidence,
    sample,
    approve: suggestion ? `Approve for ${Math.round(suggestion.suggested_lifetime_seconds / 86400)} days: ${text.approve}` : text.approve,
    dismiss: text.dismiss,
    loosens: text.loosens,
    actions: offered.length ? offered : ['dismiss', 'later'],
    ref: n.ref,
    subject: sample ? { id: `e-${n.id}`, ts: Date.parse(n.created), session: '', host: '', tool: 'Bash', event: DECISION_EVENT, cmd: sample, rule: suggestion?.rule ?? '', verdict: 'ask', deferred: false, monitored: false, tainted: false, project: n.project, approval: '', confirmedBy: '', reason: '', toolUse: '', inputHash: '' } : null,
  };
}

/**
 * @param {{ verdict: string, rule: string, reason: string, matched_span: { start: number, end: number } | null, layers: { name: string, verdict: string, rule: string, decided: boolean }[] }} r A `rules/try` answer.
 * @returns {import('./types.js').Evaluation}
 */
export function evaluationOf(r) {
  return {
    verdict: /** @type {import('./types.js').Verdict} */ (r.verdict === 'defer' ? 'ask' : r.verdict),
    rule: r.rule,
    reason: r.reason,
    span: r.matched_span,
    layers: r.layers.map((l) => ({ name: l.name, verdict: /** @type {any} */ (l.verdict === 'defer' ? 'ask' : l.verdict), rule: l.rule, decided: l.decided })),
  };
}

/** Plain sentences for the error codes of the contract; the server message is used when it is more specific. */
const ERROR_TEXT = Object.freeze({
  read_only: 'Changes are not enabled. Switch on "Enable changes" first.',
  presence_required: 'This change needs your confirmation in the system prompt.',
  presence_denied: 'The system prompt was not confirmed. Nothing was changed.',
  refused: 'The guard refused this change. Nothing was changed.',
  rate_limited: 'Too many requests. Wait a moment.',
  unavailable: 'The dashboard server is busy. Try again.',
  timeout: 'The server took too long. Nothing was changed.',
  csrf: 'The page is out of date. Reload it.',
  unauthorized: 'The session ended. Open the link from the terminal again.',
});

/**
 * @param {string} code
 * @param {string} message
 * @returns {string}
 */
export function errorText(code, message) {
  return /** @type {Record<string, string>} */ (ERROR_TEXT)[code] ?? (message || 'The server could not do that.');
}

export { SECONDS };
