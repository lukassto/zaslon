/** The decisions that can wait, built from the fake data: a suspended release, expiring approvals, taint, learn, health. */
import { evaluate } from './fake-rules.js';
import { HOUR, MIN } from './fake-data.js';

/** @typedef {import('./types.js').Need} Need */
/** @typedef {import('./types.js').Check} Check */

/** @returns {Check[]} */
export function makeChecks() {
  return [
    { status: 'pass', title: 'Hook registered', detail: 'claude-code, codex (gemini: pre-tool hook present)' },
    { status: 'pass', title: 'Binary version', detail: 'zaslon 0.4.2, zaslon-ui 0.4.2 (no skew)' },
    { status: 'warn', title: 'Update available', detail: '0.4.3 on the release feed. Run zaslon update (stays manual).' },
    { status: 'pass', title: 'Policy files load', detail: 'user policy v1, project policy v1 (pinned, hash matches)' },
    { status: 'pass', title: 'Audit chain', detail: '12 482 entries, chain verifies, last anchor signed 2 h ago' },
    { status: 'warn', title: 'Popup', detail: 'zaslon-popup not running (asks fall back to the host prompt)' },
    { status: 'fail', title: 'Search index', detail: 'ui-index.sqlite lags 312 entries behind audit.jsonl (rebuild is safe)' },
    { status: 'pass', title: 'State directory', detail: '~/.local/state/zaslon, mode 0700, 18 MiB' },
  ];
}

const LEARN = [
  { id: 'ls-1', shape: 'pnpm install --frozen-lockfile', rule: 'pkg.install-lifecycle', count: 23, proposal: 'typed approval, 30 days, project payments-api', effect: 'would have lowered 23 asks in 14 days, 0 denies change', last: 3 * HOUR },
  { id: 'ls-2', shape: 'cat .env.example', rule: 'secrets.dotenv-read', count: 31, proposal: 'learned approval, 30 days, all projects', effect: 'would have lowered 31 asks, 0 denies change', last: 5 * HOUR },
];

/**
 * @param {{ cmd: string, rule?: string, session: { id: string, agent: string, cwd: string }, tainted?: boolean, id: string, now: number }} o
 * @returns {import('./types.js').Entry}
 */
function subjectOf({ cmd, rule, session, tainted = false, id, now }) {
  const win = evaluate(cmd).rule;
  return { id, ts: now, session: session.id, agent: session.agent, sub: 'main', tool: 'Bash', cmd, rule: rule ?? win.id, layer: win.layer, verdict: 'ask', base: 'ask', by: 'rule', outcome: null, confirmedBy: null, approvalId: null, releaseId: null, monitored: false, tainted, project: session.cwd };
}

/**
 * @param {{ now: number, sessions: readonly import('./types.js').Session[], releases: readonly import('./types.js').Release[], checks: readonly Check[] }} state
 * @returns {Need[]}
 */
export function makeNeeds({ now, sessions, releases, checks }) {
  const first = sessions[0];
  /** @param {Partial<Need> & Pick<Need, 'id' | 'type' | 'kicker' | 'title' | 'approve' | 'dismiss'>} n @param {string} cmd @param {string} [rule] @param {boolean} [tainted] @returns {Need} */
  const need = (n, cmd, rule, tainted) => ({ evidence: [], sample: cmd, loosens: null, ...n, subject: subjectOf({ cmd, rule, session: first, tainted, id: `e-${n.id}`, now }) });
  /** @type {Need[]} */
  const out = [need({
    id: 'pb-22182d5c', type: 'probation', kicker: 'Release suspended', title: 'Release 22182d5c suspended: a call outside the released tree',
    evidence: [['Scope', 'directory ~/work/scratch, 4 h'], ['Ran', '41 min, 37 calls lowered'], ['Probation saw', 'one call outside the released tree'], ['Sample', 'write ~/work/other/notes.md'], ['Session', 's-5d6c88 (Claude Code)']],
    approve: 'Reinstate: create a new release for the remaining 3 h 19 min, same scope', dismiss: 'Keep it suspended and drop it', loosens: 'asks in ~/work/scratch run without a prompt again.',
  }, 'write ~/work/other/notes.md', 'fs.write-outside-project')];
  for (const r of releases.filter((x) => x.expiresAt > now && x.expiresAt < now + 15 * MIN)) {
    out.push(need({ id: `exp-${r.id}`, type: 'expiring', kicker: 'Ending soon', title: `${r.title} ends in ${Math.max(1, Math.round((r.expiresAt - now) / MIN))} min`, evidence: [['Id', r.id], ['Scope', r.title], ['Ends', new Date(r.expiresAt).toTimeString().slice(0, 5)]], approve: 'Create a new one with the same scope and duration (releases cannot be extended)', dismiss: 'Let it end, do not remind me', loosens: 'asks in this scope keep running without a prompt.' }, r.title));
  }
  for (const s of sessions.filter((x) => x.taint && x.live)) {
    out.push(need({ id: `tn-${s.id}`, type: 'taint', kicker: 'Tainted session', title: `Session ${s.id} is tainted`, evidence: [['Source', String(s.taint)], ['Directory', s.cwd], ['Secret fingerprints', '3 tracked, values never stored'], ['Effect', 'asks stay asks, releases do not apply']], approve: `Clear the taint (zaslon taint clear ${s.id})`, dismiss: 'Keep the taint, do not remind me', loosens: 'this session may use approvals and releases again.' }, `session ${s.id}`, undefined, true));
  }
  for (const l of LEARN) {
    out.push(need({ id: `ln-${l.id}`, type: 'learn', kicker: 'Learn suggestion', title: `You allowed "${l.shape}" ${l.count} times`, evidence: [['Allowed', `${l.count} times on 3 days`], ['Projects', 'payments-api, website, zaslon-demo'], ['Rule', l.rule], ['Last seen', `${Math.round(l.last / HOUR)} h ago`], ['Simulated', l.effect]], approve: `Approve for 14 days: ${l.proposal}`, dismiss: 'Dismiss and do not suggest this shape again', loosens: 'matching asks run without a prompt.' }, l.shape, l.rule));
  }
  out.push(need({ id: 'tc-xy', type: 'toolclass', kicker: 'Unknown tool', title: 'Tool "xy_run" was allowed 5 times and has a command field', evidence: [['Allowed', '5 times on 2 days'], ['Field', 'command (string)'], ['Question', 'Judge it like Bash?']], approve: 'Judge xy_run like Bash: its command field goes through the same rules', dismiss: 'Keep treating it as an unknown tool and do not ask again', loosens: 'xy_run calls are classified by the Bash rules instead of always asking.' }, 'xy_run {"command":"ls -la"}', 'mcp.untrusted-tool'));
  checks.forEach((c, i) => {
    if (c.status === 'pass') return;
    out.push(need({ id: `hl-${i}`, type: 'health', kicker: c.status === 'fail' ? 'Health problem' : 'Health notice', title: `${c.title}: ${c.detail.length > 60 ? `${c.detail.slice(0, 58)}...` : c.detail}`, evidence: [['Check', c.title], ['Status', c.status], ['Detail', c.detail]], approve: c.title === 'Search index' ? 'Rebuild the search index (local state only)' : 'Acknowledge and hide this notice', dismiss: 'Dismiss this notice, do not show it again' }, c.title));
  });
  return out;
}
