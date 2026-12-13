/** The Needs-you items and doctor checks of the fake server, in wire shapes. */

/** @returns {{ id: string, status: 'ok' | 'warn' | 'fail', message: string, fix: string }[]} */
export function wireChecks() {
  return [
    { id: 'hook', status: 'ok', message: 'Hook registered for claude-code and codex.', fix: '' },
    { id: 'version', status: 'ok', message: 'zaslon 0.4.2, zaslon-ui 0.4.2 (no skew).', fix: '' },
    { id: 'update', status: 'warn', message: 'Update available: 0.4.3 on the release feed. Run zaslon update (stays manual).', fix: 'zaslon update' },
    { id: 'policy', status: 'ok', message: 'User policy v1 and project policy v1 load, the pin matches.', fix: '' },
    { id: 'audit-chain', status: 'ok', message: '12 482 entries, chain verifies, last anchor signed 2 h ago.', fix: '' },
    { id: 'popup', status: 'warn', message: 'zaslon-popup is not running: asks fall back to the host prompt.', fix: '' },
    { id: 'index', status: 'fail', message: 'The search index lags 312 entries behind the audit log. Rebuilding is safe.', fix: 'zaslon ui reindex' },
  ];
}

/** @param {number} now @param {number} t @returns {string} */
const ago = (now, t) => (now - t < 3600000 ? `${Math.max(1, Math.round((now - t) / 60000))} min ago` : now - t < 86400000 ? `${Math.round((now - t) / 3600000)} h ago` : `${Math.round((now - t) / 86400000)} d ago`);

/** @param {readonly (readonly [string, string])[]} pairs @returns {{ label: string, value: string }[]} */
const rows = (pairs) => pairs.map(([label, value]) => ({ label, value }));

/**
 * @param {number} now
 * @param {readonly import('./types.js').WireSuggestion[]} suggestions
 * @param {readonly import('./types.js').WireApproval[]} approvals
 * @returns {import('./types.js').WireNeed[]}
 */
export function wireNeeds(now, suggestions, approvals) {
  const iso = (/** @type {number} */ t) => new Date(t).toISOString();
  /** @type {Pick<import('./types.js').WireNeed, 'sample' | 'rule' | 'approve' | 'dismiss' | 'loosens'>} */
  const none = { sample: '', rule: '', approve: '', dismiss: '', loosens: '' };
  /** @type {import('./types.js').WireNeed[]} */
  const out = [{
    id: 'pb-22182d5c', kind: 'probation_result', severity: 'warn', title: 'Approval 22182d5c suspended', detail: 'a call came from a project other than the one it was made for', project: '~/work/scratch', created: iso(now - 41 * 60000), ref: { type: 'approval', id: '22182d5c' }, actions: ['open', 'dismiss', 'later'], snoozed_until: null,
    evidence: rows([['Scope', 'write ~/work/scratch/notes.md'], ['Project', '~/work/scratch'], ['Ran', '37 calls lowered since it was created'], ['Probation saw', 'a call came from a project other than the one it was made for'], ['Created', '2 h ago']]),
    ...none, sample: 'write ~/work/scratch/notes.md', rule: 'fs.write-outside-project', dismiss: 'Keep it suspended and drop this card',
  }];
  for (const a of approvals.filter((x) => x.kind === 'release' && x.in_force && x.seconds_left < 15 * 60)) {
    out.push({
      id: `exp-${a.id}`, kind: 'release_expiring', severity: 'info', title: `${a.scope.value} ends in ${Math.max(1, Math.round(a.seconds_left / 60))} min`, detail: `Release ${a.id}, scope ${a.scope.kind} ${a.scope.value}.`, project: '', created: iso(now), ref: { type: 'approval', id: a.id }, actions: ['open', 'dismiss', 'later'], snoozed_until: null,
      evidence: rows([['Id', a.id], ['Scope', `${a.scope.kind} ${a.scope.value}`], ['Lowered', '12 calls'], ['Ends', 'in 14 min']]),
      ...none, sample: a.scope.value, dismiss: 'Let it end, do not remind me',
    });
  }
  out.push({
    id: 'tn-s-c2e8f1', kind: 'taint', severity: 'warn', title: 'Session c2e8f1 is tainted', detail: 'asks stay asks, releases do not apply', project: '~/work/infra-k8s', created: iso(now - 5 * 3600000), ref: { type: 'session', id: 's-c2e8f1' }, actions: ['open', 'dismiss', 'later'], snoozed_until: null,
    evidence: rows([['Directory', '~/work/infra-k8s'], ['Calls', '15 calls'], ['Last call', '5 h ago'], ['Effect', 'asks stay asks, releases do not apply']]),
    ...none, sample: 'session c2e8f1', dismiss: 'Keep the taint, do not remind me',
  });
  for (const s of suggestions) {
    if (s.classify) {
      const tool = s.shape.split(' ')[0];
      out.push({
        id: `ln-${s.id}`, kind: 'tool_classification', severity: 'info', title: `Tool "${tool}" was allowed ${s.runs} times and has a command field`, detail: s.why_suggested.text, project: s.project, created: s.last_seen, ref: { type: 'suggestion', id: s.id }, actions: ['approve', 'dismiss', 'later'], snoozed_until: null,
        evidence: rows([['Allowed', `${s.runs} times on ${s.distinct_days} days`], ['Class', 'cmd, judged like Bash'], ['Project', 'all projects'], ['Sample', s.shape], ['Last seen', ago(now, Date.parse(s.last_seen))], ['Question', 'Judge it like Bash?']]),
        sample: s.shape, rule: s.rule, approve: `Judge ${tool} like Bash: its calls go through the same rules`, dismiss: 'Keep treating it as an unknown tool and do not ask again', loosens: `${tool} calls are judged by the Bash rules instead of always asking.`,
      });
      continue;
    }
    out.push({
      id: `ln-${s.id}`, kind: 'learn_suggestion', severity: 'info', title: `You allowed "${s.shape}" ${s.runs} times`, detail: s.why_suggested.text, project: s.project, created: s.last_seen, ref: { type: 'suggestion', id: s.id }, actions: ['approve', 'dismiss', 'later'], snoozed_until: null,
      evidence: rows([['Allowed', `${s.runs} times on ${s.distinct_days} days`], ['Project', s.project || 'all projects'], ['Rule', s.rule], ['Last seen', ago(now, Date.parse(s.last_seen))], ['Why suggested', s.why_suggested.text]]),
      sample: s.shape, rule: s.rule, approve: `Approve for ${Math.round(s.suggested_lifetime_seconds / 86400)} days: allow this shape, matching asks run without a prompt`, dismiss: 'Dismiss and do not suggest this shape again', loosens: 'matching asks run without a prompt.',
    });
  }
  out.push({
    id: 'hl-popup', kind: 'health', severity: 'info', title: 'popup: zaslon-popup is not running', detail: 'Asks fall back to the host prompt.', project: '', created: iso(now), ref: { type: 'check', id: 'popup' }, actions: ['open', 'dismiss', 'later'], snoozed_until: null,
    evidence: rows([['Check', 'popup'], ['Status', 'warn'], ['Detail', 'zaslon-popup is not running: asks fall back to the host prompt.']]),
    ...none, sample: 'popup', dismiss: 'Dismiss this notice, do not show it again',
  });
  out.push({
    id: 'hl-index', kind: 'health', severity: 'critical', title: 'index: The search index lags 312 entries behind the audit log', detail: 'Rebuilding is safe: zaslon ui reindex.', project: '', created: iso(now), ref: { type: 'check', id: 'index' }, actions: ['open', 'later'], snoozed_until: null,
    evidence: rows([['Check', 'index'], ['Status', 'fail'], ['Detail', 'The search index lags 312 entries behind the audit log. Rebuilding is safe.'], ['Fix', 'zaslon ui reindex']]),
    ...none, sample: 'index',
  });
  return out;
}
