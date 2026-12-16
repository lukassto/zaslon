/** The Needs-you items and doctor checks of the fake server, in wire shapes, worded in the language of the request. */
import { textIn, whyText } from './fake-text.js';

/** @typedef {import('./fake-text.js').Lang} Lang */

/** @param {Lang} [lang] @returns {{ id: string, status: 'ok' | 'warn' | 'fail', message: string, fix: string, fix_note: string }[]} */
export function wireChecks(lang = 'en') {
  const x = textIn(lang);
  return [
    { id: 'host.hook.post', status: 'ok', message: x('check.hook'), fix: '', fix_note: '' },
    { id: 'version', status: 'ok', message: x('check.version'), fix: '', fix_note: '' },
    { id: 'update', status: 'warn', message: x('check.update'), fix: 'zaslon update', fix_note: '' },
    { id: 'policy', status: 'ok', message: x('check.policy'), fix: '', fix_note: '' },
    { id: 'audit-chain', status: 'ok', message: x('check.audit-chain', { ago: x('time.hour_ago', { n: 2 }) }), fix: '', fix_note: '' },
    { id: 'host.hook.pre', status: 'warn', message: x('check.hook_pre'), fix: 'zaslon init', fix_note: x('check.hook_pre.fix') },
    { id: 'index', status: 'fail', message: x('check.index'), fix: 'zaslon ui reindex', fix_note: '' },
  ];
}

/**
 * @param {number} now
 * @param {readonly import('./types.js').WireSuggestion[]} suggestions
 * @param {readonly import('./types.js').WireApproval[]} approvals
 * @param {Lang} [lang]
 * @returns {import('./types.js').WireNeed[]}
 */
export function wireNeeds(now, suggestions, approvals, lang = 'en') {
  const x = textIn(lang);
  const iso = (/** @type {number} */ t) => new Date(t).toISOString();
  /** @param {number} t */
  const ago = (t) => (now - t < 3600000 ? x('time.min_ago', { n: Math.max(1, Math.round((now - t) / 60000)) }) : now - t < 86400000 ? x('time.hour_ago', { n: Math.round((now - t) / 3600000) }) : x('time.day_ago', { n: Math.round((now - t) / 86400000) }));
  /** @param {readonly (readonly [string, string])[]} pairs @returns {{ label: string, value: string }[]} */
  const rows = (pairs) => pairs.map(([label, value]) => ({ label: x(`label.${label}`), value }));
  /** @type {Pick<import('./types.js').WireNeed, 'sample' | 'rule' | 'approve' | 'dismiss' | 'loosens'>} */
  const none = { sample: '', rule: '', approve: '', dismiss: '', loosens: '' };
  const signal = x('probation.signal');
  /** @type {import('./types.js').WireNeed[]} */
  const out = [{
    id: 'pb-22182d5c', kind: 'probation_result', severity: 'warn', title: x('probation.title', { id: '22182d5c' }), detail: signal, project: '~/work/scratch', created: iso(now - 41 * 60000), ref: { type: 'approval', id: '22182d5c' }, actions: ['open', 'dismiss', 'later'], snoozed_until: null,
    evidence: rows([['scope', 'write ~/work/scratch/notes.md'], ['project', '~/work/scratch'], ['ran', x('value.ran', { calls: 37 })], ['saw', signal], ['created', x('time.hour_ago', { n: 2 })]]),
    ...none, sample: 'write ~/work/scratch/notes.md', rule: 'fs.write-outside-project', dismiss: x('probation.dismiss'),
  }];
  for (const a of approvals.filter((r) => r.kind === 'release' && r.in_force && r.seconds_left < 15 * 60)) {
    out.push({
      id: `exp-${a.id}`, kind: 'release_expiring', severity: 'info', title: x('expiring.title', { what: a.scope.value, left: x('time.left_min', { n: Math.max(1, Math.round(a.seconds_left / 60)) }) }), detail: x('expiring.detail', { id: a.id, kind: a.scope.kind, value: a.scope.value }), project: '', created: iso(now), ref: { type: 'approval', id: a.id }, actions: ['open', 'dismiss', 'later'], snoozed_until: null,
      evidence: rows([['id', a.id], ['scope', `${a.scope.kind} ${a.scope.value}`], ['lowered', x('value.calls', { calls: 12 })], ['ends', x('value.in_min', { n: 14 })]]),
      ...none, sample: a.scope.value, dismiss: x('expiring.dismiss'),
    });
  }
  out.push({
    id: 'tn-s-c2e8f1', kind: 'taint', severity: 'warn', title: x('taint.title', { session: 'c2e8f1' }), detail: x('value.effect'), project: '~/work/infra-k8s', created: iso(now - 5 * 3600000), ref: { type: 'session', id: 's-c2e8f1' }, actions: ['open', 'dismiss', 'later'], snoozed_until: null,
    evidence: rows([['directory', '~/work/infra-k8s'], ['calls', x('value.calls', { calls: 15 })], ['last_call', x('time.hour_ago', { n: 5 })], ['effect', x('value.effect')]]),
    ...none, sample: 'session c2e8f1', dismiss: x('taint.dismiss'),
  });
  for (const s of suggestions) {
    const why = whyText(lang, s);
    const times = x('value.times_days', { runs: s.runs, days: s.distinct_days });
    if (s.classify) {
      const tool = s.shape.split(' ')[0];
      out.push({
        id: `ln-${s.id}`, kind: 'tool_classification', severity: 'info', title: x('class.title', { tool, runs: s.runs, field: x('class.field_cmd') }), detail: why, project: s.project, created: s.last_seen, ref: { type: 'suggestion', id: s.id }, actions: ['approve', 'dismiss', 'later'], snoozed_until: null,
        evidence: rows([['allowed', times], ['class', x('value.class_like', { class: 'cmd', stand_in: 'Bash' })], ['project', x('value.all_projects')], ['sample', s.shape], ['last_seen', ago(Date.parse(s.last_seen))], ['question', x('value.question', { stand_in: 'Bash' })]]),
        sample: s.shape, rule: s.rule, approve: x('class.approve', { tool, stand_in: 'Bash' }), dismiss: x('class.dismiss'), loosens: x('class.loosens', { tool, stand_in: 'Bash' }),
      });
      continue;
    }
    out.push({
      id: `ln-${s.id}`, kind: 'learn_suggestion', severity: 'info', title: x('learn.title', { shape: s.shape, runs: s.runs }), detail: why, project: s.project, created: s.last_seen, ref: { type: 'suggestion', id: s.id }, actions: ['approve', 'dismiss', 'later'], snoozed_until: null,
      evidence: rows([['allowed', times], ['project', s.project || x('value.all_projects')], ['rule', s.rule], ['last_seen', ago(Date.parse(s.last_seen))], ['why', why]]),
      sample: s.shape, rule: s.rule, approve: x('learn.approve', { days: Math.round(s.suggested_lifetime_seconds / 86400) }), dismiss: x('learn.dismiss'), loosens: x('learn.loosens'),
    });
  }
  out.push({
    id: 'hl-hook-pre', kind: 'health', severity: 'info', title: x('health.hook_pre.title'), detail: x('health.hook_pre.detail'), project: '', created: iso(now), ref: { type: 'check', id: 'host.hook.pre' }, actions: ['open', 'dismiss', 'later'], snoozed_until: null,
    evidence: rows([['check', 'host.hook.pre'], ['status', 'warn'], ['detail', x('check.hook_pre')], ['fix', x('check.hook_pre.fix')]]),
    ...none, sample: 'host.hook.pre', dismiss: x('health.dismiss'),
  });
  out.push({
    id: 'hl-index', kind: 'health', severity: 'critical', title: x('health.index.title'), detail: x('health.index.detail'), project: '', created: iso(now), ref: { type: 'check', id: 'index' }, actions: ['open', 'later'], snoozed_until: null,
    evidence: rows([['check', 'index'], ['status', 'fail'], ['detail', x('check.index')], ['fix', 'zaslon ui reindex']]),
    ...none, sample: 'index',
  });
  return out;
}
