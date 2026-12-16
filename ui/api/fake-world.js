/** @typedef {import('./types.js').WireEvent} WireEvent */

/** The state behind the fake server, in the wire shapes of the contract: events, sessions, approvals, needs, rules. */
import { RULES, wireRule } from './fake-rules.js';
import { DAY, HOUR, makeAudit, makeReleases } from './fake-data.js';

const HOSTS = Object.freeze({ 'Claude Code': 'claude-code', 'Codex CLI': 'codex', 'Gemini CLI': 'gemini' });
const SAMPLE_HASH = 'abcdef0123456789';

/** @param {string} text @returns {string} A stable 64 digit hex string for a command. */
function hashOf(text) {
  let h = 0;
  for (const c of text) h = (Math.imul(h, 31) + c.charCodeAt(0)) | 0;
  return (Math.abs(h).toString(16).padStart(8, '0') + SAMPLE_HASH).repeat(4).slice(0, 64);
}

/** The wire's `decided_by` for the generated `by` values; a monitored or plain rule decision is the rule's. */
const DECIDED_BY = Object.freeze({ typed: 'approval', learned: 'learned', release: 'release', monitor: 'monitor', tool_class: 'tool_class', human_yes: 'human_yes', human_no: 'human_no' });

/** @param {{ by?: string }} e @returns {WireEvent['decided_by']} */
function decidedBy(e) {
  return /** @type {WireEvent['decided_by']} */ (DECIDED_BY[/** @type {keyof typeof DECIDED_BY} */ (e.by ?? '')] ?? 'rule');
}

/**
 * @param {{ id: string, ts: number, session: string, agent: string, tool: string, cmd: string, rule: string, verdict: string, monitored: boolean, tainted: boolean, project: string, approval: string, confirmedBy: string, by?: string, outcome?: string | null }} e A generated audit entry.
 * @returns {import('./types.js').WireEvent}
 */
export function wireEvent(e) {
  const { agent } = e;
  return {
    id: e.id, time: new Date(e.ts).toISOString(), session: e.session, event: 'pre', tool: e.tool, verdict: /** @type {WireEvent['verdict']} */ (e.verdict), rule: e.rule, monitored: e.monitored,
    reason: e.approval ? 'approval' : e.monitored ? 'monitor' : e.verdict === 'ask' ? 'ask' : 'rule', input_sha256: hashOf(e.cmd), preview: e.cmd, shape: e.cmd,
    host: HOSTS[/** @type {keyof typeof HOSTS} */ (agent)] ?? 'claude-code', project: e.project, tainted: e.tainted, approval: e.approval, confirmed_by: e.confirmedBy ?? '', tool_use: `tu-${e.id}`, decided_by: decidedBy(e), outcome: /** @type {WireEvent['outcome']} */ (e.outcome ?? ''),
  };
}

/**
 * Generated entries come with the old internal fields; this keeps the ones the wire has.
 * @param {number} now
 */
export function buildWorld(now) {
  const audit = makeAudit(now);
  /** @param {any} e */
  const toEntry = (e) => ({ ...e, approval: e.approvalId ?? e.releaseId ?? '', confirmedBy: e.confirmedBy ?? '' });
  const events = audit.entries.map((e) => wireEvent(toEntry(e)));
  const sessions = audit.sessions.map((s) => {
    const mine = events.filter((e) => e.session === s.id);
    const times = mine.map((e) => Date.parse(e.time));
    return { id: s.id, first: new Date(Math.min(...times, s.started)).toISOString(), last: new Date(Math.max(...times, s.live ? now : 0, s.started)).toISOString(), calls: mine.length, allow: mine.filter((e) => e.verdict === 'allow').length, ask: mine.filter((e) => e.verdict === 'ask').length, deny: mine.filter((e) => e.verdict === 'deny').length, tainted: Boolean(s.taint), projects: [s.cwd], hosts: [HOSTS[/** @type {keyof typeof HOSTS} */ (s.agent)] ?? 'claude-code'], taint_source: s.taint ?? '', taint_at: s.taint ? new Date(Math.max(Math.min(...times), s.started)).toISOString() : '', subagent_types: [...new Set(audit.entries.filter((e) => e.session === s.id && e.sub !== 'main').map((e) => e.sub))], ran: mine.filter((e) => e.outcome === 'ran').length, stopped: mine.filter((e) => e.outcome === 'stopped').length };
  });
  return { events, sessions, approvals: approvals(now, sessions), history: history(now), rules: rules(), next: () => wireEvent(toEntry(audit.next())), suggestions: suggestions(now) };
}

/** @param {number} now @param {{ id: string, projects: string[] }[]} sessions @returns {import('./types.js').WireApproval[]} */
function approvals(now, sessions) {
  const iso = (/** @type {number} */ t) => new Date(t).toISOString();
  const first = sessions[0];
  const typed = [
    { id: 'a-0411', shape: 'pnpm install --frozen-lockfile', created: now - 2 * DAY, expires: now + 5 * DAY, kind: /** @type {const} */ ('typed') },
    { id: 'l-0021', shape: 'cat .env.example', created: now - 4 * DAY, expires: now + 26 * DAY, kind: /** @type {const} */ ('learned') },
  ].map((a) => ({ id: a.id, kind: a.kind, scope: { kind: 'project', value: first.projects[0] }, shape: a.shape, project: first.projects[0], created: iso(a.created), expires: iso(a.expires), seconds_left: Math.round((a.expires - now) / 1000), active: true, in_force: true, suggestion: '', lowered: 9, by: /** @type {const} */ ('cli'), release: null, evidence: null }));
  const releases = makeReleases(now).map((r) => {
    const bySession = r.title.startsWith('session');
    return { id: r.id, kind: /** @type {const} */ ('release'), scope: { kind: bySession ? 'session' : 'dir', value: r.title.split(' ').slice(1).join(' ') }, shape: '', project: '', created: iso(r.createdAt), expires: iso(r.expiresAt), seconds_left: Math.max(0, Math.round((r.expiresAt - now) / 1000)), active: r.expiresAt > now, in_force: r.expiresAt > now, suggestion: '', lowered: 12, by: /** @type {const} */ ('ui'), release: { scope: /** @type {'session' | 'dir'} */ (bySession ? 'session' : 'dir'), dir: bySession ? '' : r.title.split(' ')[1], session: bySession ? r.title.split(' ')[1] : '', subagents: false }, evidence: null };
  });
  return [...typed, ...releases];
}

/** @param {number} now @returns {import('./types.js').WireHistory[]} Approvals that ended, newest first. */
function history(now) {
  const iso = (/** @type {number} */ t) => new Date(t).toISOString();
  return [
    { id: 'r-29', kind: 'release', title: 'directory ~/work/website', project: '~/work/website', state: 'expired', lowered: 112, by: 'ui', created: iso(now - 26 * HOUR), ended: iso(now - 22 * HOUR) },
    { id: 'a-0409', kind: 'typed', title: 'docker compose up *', project: '~/work/payments-api', state: 'revoked', lowered: 6, by: 'cli', created: iso(now - 3 * DAY), ended: iso(now - 26 * HOUR) },
  ];
}

function rules() {
  return RULES.map((r) => wireRule(r));
}

/** @param {number} now */
function suggestions(now) {
  /** @param {{ id: string, rule: string, shape: string, project: string, runs: number, days: number, ago: number, text: string }} o */
  const one = ({ id, rule, shape, project, runs, days, ago, text }) => ({ id, rule, pack: rule.split('.')[0], shape, tool: 'Bash', project, runs, distinct_days: days, first_seen: new Date(now - 10 * 86400000).toISOString(), last_seen: new Date(now - ago).toISOString(), suggested_lifetime_seconds: 14 * 86400, reason: 'repeated', why_suggested: { text, min_runs: 5, min_distinct_days: 2, window_days: 14 }, classify: '' });
  return [
    one({ id: 'ls-1', rule: 'pkg.install-lifecycle', shape: 'pnpm install --frozen-lockfile', project: '~/work/payments-api', runs: 23, days: 3, ago: 3 * HOUR, text: 'Allowed 23 times on 3 days, 0 denies would change.' }),
    one({ id: 'ls-2', rule: 'secrets.dotenv-read', shape: 'cat .env.example', project: '', runs: 31, days: 4, ago: 5 * HOUR, text: 'Allowed 31 times on 4 days, 0 denies would change.' }),
    { ...one({ id: 'ls-3', rule: 'zaslon.unknown-tool', shape: 'xy_run command', project: '', runs: 5, days: 2, ago: 24 * HOUR, text: 'Allowed 5 times on 2 days.' }), tool: 'xy_run', suggested_lifetime_seconds: 0, classify: 'cmd' },
  ];
}
