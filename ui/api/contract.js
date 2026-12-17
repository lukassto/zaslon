/**
 * Adapters from the wire shapes of the dashboard API contract to the view models the pages use. Everything the
 * pages derive from a wire field (who decided, whether a session is live, what a card offers) is decided here, once.
 */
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
    outcome: e.outcome,
  };
}

/**
 * @param {import('./types.js').WireSession} s
 * @param {number} now
 * @returns {import('./types.js').Session}
 */
export function sessionOf(s, now) {
  const last = Date.parse(s.last);
  return { id: s.id, first: Date.parse(s.first), last, live: now - last < LIVE_WINDOW_MS, tainted: s.tainted, projects: s.projects, hosts: s.hosts, taintAt: s.taint_at ? Date.parse(s.taint_at) : null, stats: { calls: s.calls, asks: s.ask, denies: s.deny } };
}

/**
 * One group of a search answer: a rule with its calls and the words that matched it, or a session with its matching calls.
 * @param {any} g A `SearchGroup` of the contract.
 * @param {number} now
 * @returns {import('./types.js').SearchGroup}
 */
export function searchGroupOf(g, now) {
  return { key: g.key, rule: g.rule, session: g.session ? sessionOf(g.session, now) : null, matched: g.matched, count: g.count, entries: g.items.map(entryOf) };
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
 * @returns {import('./types.js').Need}
 */
export function needOf(n) {
  const offered = n.actions.filter((a) => a === 'approve' || a === 'dismiss' || a === 'later' || a === 'open');
  return {
    id: n.id,
    kind: n.kind,
    type: NEED_TEXT[n.kind].type,
    kicker: kickerOf(n),
    title: n.title,
    evidence: n.evidence.map((e) => [e.label, e.value]),
    sample: n.sample || undefined,
    approve: n.approve,
    dismiss: n.dismiss,
    loosens: n.loosens || null,
    actions: offered.length ? offered : ['dismiss', 'later'],
    ref: n.ref,
    subject: n.sample && n.rule ? { id: `e-${n.id}`, ts: Date.parse(n.created), session: '', host: '', tool: 'Bash', event: DECISION_EVENT, cmd: n.sample, rule: n.rule, verdict: 'ask', deferred: false, monitored: false, tainted: false, project: n.project, approval: '', confirmedBy: '', reason: '', toolUse: '', inputHash: '' } : null,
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
  csrf: 'The page lost its session key. Open the link from the terminal again.',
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
