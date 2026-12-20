import { ui } from '../index.js';
import { formatAbs } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { lifetime, note } from './kit.js';

const EVIDENCE_ROWS = 8;

/**
 * The lines of the approval that Approve would add, as a diff against the approvals the person has now. The server
 * builds the approval the same way, so the block shows the exact record and not a paraphrase.
 * @param {any} ev The evidence document of one suggestion.
 * @returns {import('../components/codeblock/codeblock.js').CodeblockProps['diff']}
 */
export function createdLines(ev) {
  const s = ev.suggestion;
  const after = ev.approval_after;
  return [
    [' ', 'approvals:'],
    ['+', `  - kind: ${t('learn.created.kind_value')}`],
    ['+', `    rule: ${s.rule}`],
    ['+', `    shape: ${s.shape}`],
    ['+', `    scope: ${after.scope.kind} ${after.scope.value}`],
    ['+', `    expires: ${t('learn.created.expires_value', { lifetime: lifetime(s.suggested_lifetime_seconds), when: formatAbs(Date.parse(after.expires)) })}`],
    [' ', `    recorded_as: ${t('learn.created.recorded_value')}`],
  ];
}

/** @param {any} ev @returns {Node} The recorded runs, collapsed: the proof is one click away and never in the way. */
function evidenceOf(ev) {
  const s = ev.suggestion;
  const grid = ui.Datagrid({
    columns: [{ key: 'time', label: t('learn.col.date'), render: (v) => formatAbs(Date.parse(v)) }, { key: 'project', label: t('learn.col.project') }, { key: 'session', label: t('learn.col.session') }, { key: 'shape', label: t('learn.col.shape') }],
    rows: ev.events.slice(0, EVIDENCE_ROWS),
  });
  const more = ev.events.length > EVIDENCE_ROWS ? note(t('learn.older_runs', { n: ev.events.length - EVIDENCE_ROWS, shape: s.shape })) : null;
  return ui.Section({ title: t('learn.evidence.title'), summary: t('learn.evidence.summary', { n: s.runs }), body: ui.Stack({ children: [grid.el, more] }) }).el;
}

/**
 * What the card shows under the facts once the evidence has loaded: what would be created, the probation, why it was
 * suggested with the asks per day, and the collapsed evidence.
 * @param {any} ev The evidence document of one suggestion.
 * @returns {Node}
 */
export function caseOf(ev) {
  const s = ev.suggestion;
  const days = ev.per_day;
  return ui.Stack({ gap: 'lg', children: [
    ui.Stack({ gap: 'xs', children: [ui.Text({ text: t('learn.created.title'), tone: 'dim', as: 'p' }), ui.Codeblock({ variant: 'diff', diff: createdLines(ev) })] }),
    note(ev.probation.message),
    ui.Stack({ gap: 'sm', children: [
      note(t('learn.why.text', { text: s.why_suggested.text, runs: s.why_suggested.min_runs, days: s.why_suggested.min_distinct_days, window: s.why_suggested.window_days })),
      ui.Chart({ title: t('learn.chart.title'), series: [{ name: t('learn.chart.series'), values: days.map((/** @type {any} */ d) => d.count) }], labels: [days[0].day, days.at(-1).day] }),
    ] }),
    evidenceOf(ev),
  ] });
}
