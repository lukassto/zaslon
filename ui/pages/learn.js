import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { formatAbs, formatAgo } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { Loaded, lifetime, messageOf, note } from './kit.js';

const EVIDENCE_ROWS = 8;

/** @param {any} s @returns {import('../components/needcard/needcard.js').NeedItem} */
function needOf(s) {
  const days = lifetime(s.suggested_lifetime_seconds);
  return {
    id: s.id, type: 'learn', kicker: t('learn.kicker'), title: t('learn.title', { shape: s.shape, runs: s.runs }), sample: s.shape,
    evidence: [[t('learn.fact.asked'), t('learn.times_on_days', { runs: s.runs, days: s.distinct_days })], [t('learn.fact.rule'), s.rule], [t('learn.fact.project'), s.project], [t('learn.fact.last_seen'), formatAgo(Date.parse(s.last_seen), clock().now())]],
    approve: t('learn.approve', { days, shape: s.shape, project: s.project }), dismiss: t('learn.dismiss'), loosens: t('learn.loosens'),
  };
}

/** @param {any} ev The evidence document of one suggestion. @returns {Node} */
function caseOf(ev) {
  const s = ev.suggestion;
  const after = ev.approval_after;
  const grid = ui.Datagrid({
    columns: [{ key: 'time', label: t('learn.col.date'), render: (v) => formatAbs(Date.parse(v)) }, { key: 'project', label: t('learn.col.project') }, { key: 'session', label: t('learn.col.session') }, { key: 'shape', label: t('learn.col.shape') }],
    rows: ev.events.slice(0, EVIDENCE_ROWS),
  });
  const more = ev.events.length > EVIDENCE_ROWS ? note(t('learn.older_runs', { n: ev.events.length - EVIDENCE_ROWS, shape: s.shape })) : null;
  return ui.Stack({ children: [
    ui.Facts({ rows: [[t('learn.fact.allowed'), t('learn.times_on_days', { runs: s.runs, days: s.distinct_days })], [t('learn.fact.projects'), s.project], [t('learn.fact.last_seen'), formatAgo(Date.parse(s.last_seen), clock().now())]] }),
    ui.Card({ variant: 'box', title: t('learn.created.title'), body: ui.Facts({ rows: [[t('learn.created.kind'), t('learn.created.kind_value')], [t('learn.fact.rule'), s.rule], [t('learn.col.shape'), s.shape], [t('learn.created.scope'), `${after.scope.kind} ${after.scope.value}`], [t('learn.created.expires'), t('learn.created.expires_value', { lifetime: lifetime(s.suggested_lifetime_seconds), when: formatAbs(Date.parse(after.expires)) })], [t('learn.created.recorded_as'), t('learn.created.recorded_value')]] }) }),
    ui.Card({ variant: 'box', title: t('learn.probation.title'), body: ui.Bullets(ev.probation.message.split('. ').filter(Boolean).map((/** @type {string} */ x) => (x.endsWith('.') ? x : `${x}.`))) }),
    ui.Card({ variant: 'box', title: t('learn.why.title'), body: ui.Stack({ gap: 'sm', children: [note(t('learn.why.text', { text: s.why_suggested.text, runs: s.why_suggested.min_runs, days: s.why_suggested.min_distinct_days, window: s.why_suggested.window_days })), ui.Chart({ title: t('learn.chart.title'), series: [{ name: t('learn.chart.series'), values: ev.per_day.map((/** @type {any} */ d) => d.count) }], labels: [ev.per_day[0].day, ev.per_day.at(-1).day] })] }) }),
    ui.Section({ title: t('learn.evidence.title'), summary: t('learn.evidence.summary', { n: s.runs }), body: ui.Stack({ children: [grid.el, more] }) }).el,
  ] });
}

/** @param {readonly any[]} held @returns {Node} */
function heldBack(held) {
  return ui.Section({ title: t('learn.held.title'), summary: t('learn.held.summary', { n: held.length }), body: ui.Stack({ children: [
    note(t('learn.held.note')),
    ui.Table({ columns: [t('learn.held.col.pattern'), t('learn.col.project'), t('learn.held.col.why')], rows: held.map((x) => ({ cells: [ui.Text({ text: x.shape, mono: true }), x.project, x.reason] })) }),
  ] }) }).el;
}

/**
 * Learn: one suggestion at a time, with the same stack, rail and motion as Needs you, and the full case below the card.
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx) {
  /** @type {any[]} */
  let suggestions = [];
  const stack = ui.NeedStack({
    title: t('learn.suggestions'),
    getItems: () => suggestions.map((s) => ({ ...needOf(s), apply: () => ctx.admin.applySuggestion(s.id).then(() => ctx.onWrite?.(), (e) => ctx.toast(t('learn.apply_failed', { message: messageOf(e) }), { kind: 'warn' })), drop: () => ctx.admin.dismissSuggestion(s.id, 0).catch((e) => ctx.toast(t('learn.dismiss_failed', { message: messageOf(e) }), { kind: 'warn' })) })),
    confirm: (item) => ctx.guard.ask({ title: t('learn.confirm.title', { sample: item.sample }), lines: [item.approve, t('learn.confirm.probation')], never: t('learn.never'), loosens: item.loosens ?? undefined, cta: t('common.approve') }),
    notify: (message, options) => {
      ctx.toast(message, options);
    },
    empty: t('learn.empty'),
    cli: ui.Cli({ text: 'zaslon learn', onCopy: ctx.copy }),
    caseOf: (item) => Loaded(() => ctx.admin.learnEvidence(item.id), caseOf).el,
  });
  const body = Loaded(() => ctx.admin.learn(), (state) => {
    suggestions = state.suggestions;
    stack.sync();
    return state.held_back.length ? heldBack(state.held_back) : [];
  });
  const onKey = (/** @type {KeyboardEvent} */ e) => {
    const typing = /^(INPUT|TEXTAREA|SELECT)$/.test((/** @type {HTMLElement} */ (e.target)).tagName);
    if (typing || e.metaKey || e.ctrlKey || e.altKey || document.querySelector('dialog[open]')) return;
    stack.handleKey(e.key);
  };
  document.addEventListener('keydown', onKey);
  const el = ui.Stack({ gap: 'lg', measure: 'reading', children: [note(t('learn.intro')), stack.el, body.el] });
  return { el, destroy() { document.removeEventListener('keydown', onKey); stack.destroy(); } };
}
