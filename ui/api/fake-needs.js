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

/**
 * @param {number} now
 * @param {readonly import('./types.js').WireSuggestion[]} suggestions
 * @param {readonly import('./types.js').WireApproval[]} approvals
 * @returns {import('./types.js').WireNeed[]}
 */
export function wireNeeds(now, suggestions, approvals) {
  const iso = (/** @type {number} */ t) => new Date(t).toISOString();
  /** @type {import('./types.js').WireNeed[]} */
  const out = [{ id: 'pb-22182d5c', kind: 'probation_result', severity: 'warn', title: 'Release 22182d5c suspended: a call outside the released tree', detail: 'Probation saw one call outside the released tree: write ~/work/other/notes.md (directory ~/work/scratch, 4 h).', project: '~/work/scratch', created: iso(now - 41 * 60000), ref: { type: 'release', id: 'r-31' }, actions: ['open', 'later'], snoozed_until: null, evidence: [] }];
  for (const a of approvals.filter((x) => x.kind === 'release' && x.in_force && x.seconds_left < 15 * 60)) {
    out.push({ id: `exp-${a.id}`, kind: 'release_expiring', severity: 'info', title: `${a.scope.value} ends in ${Math.max(1, Math.round(a.seconds_left / 60))} min`, detail: `Release ${a.id}, scope ${a.scope.kind} ${a.scope.value}.`, project: '', created: iso(now), ref: { type: 'release', id: a.id }, actions: ['open', 'later'], snoozed_until: null, evidence: [] });
  }
  out.push({ id: 'tn-s-c2e8f1', kind: 'taint', severity: 'warn', title: 'Session s-c2e8f1 is tainted', detail: 'A web page was read at 09:41 (docs.example.org). Asks stay asks, releases do not apply.', project: '~/work/infra-k8s', created: iso(now - 5 * 3600000), ref: { type: 'session', id: 's-c2e8f1' }, actions: ['open', 'later'], snoozed_until: null, evidence: [] });
  for (const s of suggestions) {
    out.push({ id: `ln-${s.id}`, kind: 'learn_suggestion', severity: 'info', title: `You allowed "${s.shape}" ${s.runs} times`, detail: s.why_suggested.text, project: s.project, created: s.last_seen, ref: { type: 'suggestion', id: s.id }, actions: ['approve', 'dismiss', 'later'], snoozed_until: null, evidence: [] });
  }
  out.push({ id: 'tc-xy', kind: 'tool_classification', severity: 'info', title: 'Tool "xy_run" was allowed 5 times and has a command field', detail: 'Judge it like Bash?', project: '', created: iso(now - 86400000), ref: { type: 'tool', id: 'xy_run' }, actions: ['open', 'dismiss', 'later'], snoozed_until: null, evidence: [] });
  out.push({ id: 'hl-popup', kind: 'health', severity: 'info', title: 'Popup: zaslon-popup is not running', detail: 'Asks fall back to the host prompt.', project: '', created: iso(now), ref: { type: 'check', id: 'popup' }, actions: ['open', 'dismiss', 'later'], snoozed_until: null, evidence: [] });
  out.push({ id: 'hl-index', kind: 'health', severity: 'critical', title: 'Search index lags 312 entries behind the audit log', detail: 'Rebuilding is safe: zaslon ui reindex.', project: '', created: iso(now), ref: { type: 'check', id: 'index' }, actions: ['open', 'later'], snoozed_until: null, evidence: [] });
  return out;
}
