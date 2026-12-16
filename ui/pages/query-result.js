import { ui } from '../index.js';
import { toCsv, toRecords, pickChart } from '../lib/sql.js';
import { formatAbs } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { note } from './kit.js';

const TIME_COLUMNS = new Set(['ts', 'created', 'expires', 'started', 'last_seen']);
const VERDICT_COLUMNS = new Set(['verdict', 'base_verdict']);
const CHART_TOP = 4;
/** A chart adds something only for a plain "name and number" result; with more columns it would show one of several. */
const CHART_COLUMNS = 2;

/** @param {string} name @param {boolean} numeric @returns {import('../components/datagrid/datagrid.js').Column} */
function columnOf(name, numeric) {
  // The header is the user's SQL name, so it stays as typed and is set in monospace.
  if (VERDICT_COLUMNS.has(name)) return { key: name, mono: true, render: (v) => (['allow', 'ask', 'deny'].includes(v) ? ui.Chip({ verdict: v }) : String(v ?? '')) };
  if (TIME_COLUMNS.has(name) && numeric) return { key: name, mono: true, numeric, render: (v) => (typeof v === 'number' ? formatAbs(v) : String(v ?? '')) };
  return { key: name, mono: true, numeric };
}

/**
 * The chart a result earns, or null: only a result of one text and one number column with several rows, so the chart
 * is not the grid again with more columns hidden.
 * @param {{ columns: string[], rows: any[][] }} result
 * @returns {ReturnType<typeof pickChart>}
 */
export function chartPlanFor(result) {
  return result.columns.length === CHART_COLUMNS ? pickChart(result.columns, result.rows) : null;
}

/**
 * A query result: heading, sortable grid with row selection, a collapsed chart, CSV export and "Draft a rule". The ticks
 * select the rows that export and draft act on; with no tick they act on all rows, and the buttons say which.
 * @param {{ columns: string[], rows: any[][], truncated: boolean, elapsed_ms: number }} result
 * @param {{ maxRows: number, download: (name: string, text: string, mime: string) => void, toast: (message: string) => void, onDraft: (records: Record<string, unknown>[]) => void }} io
 * @returns {HTMLElement}
 */
export function resultView({ columns, rows, truncated, elapsed_ms: ms }, { maxRows, download, toast, onDraft }) {
  const records = toRecords(columns, rows);
  const grid = ui.Datagrid({ selectable: true, rows: records, onSelect: () => paintActions(), columns: columns.map((c, i) => columnOf(c, rows.length > 0 && rows.every((r) => typeof r[i] === 'number'))) });
  const plan = chartPlanFor({ columns, rows });
  const chosen = () => (grid.selected().length ? grid.selected() : grid.sortedRows());
  const exportBtn = ui.Button({ label: '', size: 'sm', onClick: () => {
    const picked = chosen();
    download('zaslon-query.csv', toCsv(columns, picked.map((r) => columns.map((c) => r[c]))), 'text/csv');
    toast(t('query.result.exported', { n: picked.length }));
  } });
  const draftBtn = ui.Button({ label: '', variant: 'primary', size: 'sm', onClick: () => onDraft(chosen()) });
  function paintActions() {
    const picked = grid.selected().length > 0;
    const n = picked ? grid.selected().length : records.length;
    exportBtn.textContent = t('query.result.export', { picked: String(picked), n });
    draftBtn.textContent = t('query.result.draft', { picked: String(picked), n });
  }
  paintActions();
  const head = ui.Stack({ gap: 'xs', children: [
    ui.Text({ text: t('query.result.heading', { rows: rows.length, columns: columns.length }), as: 'h3' }),
    note(t('query.result.names_hint')),
  ] });
  const foot = ui.Stack({ gap: 'sm', children: [
    ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Text({ text: t('query.result.count', { rows: rows.length, truncated: String(truncated), max: maxRows, ms }), tone: 'dim', num: true }), ui.Spacer(), exportBtn, draftBtn] }),
    records.length ? note(t('query.result.select_hint')) : null,
  ] });
  const chart = plan ? ui.Section({ title: t('query.result.chart_title', { value: plan.value, label: plan.label }), summary: t('query.result.chart_summary'), body: chartOf(plan) }).el : null;
  return ui.Stack({ gap: 'sm', children: [head, grid.el, chart, foot] });
}

/** @param {NonNullable<ReturnType<typeof pickChart>>} plan */
function chartOf(plan) {
  if (plan.kind === 'line') return ui.Chart({ title: plan.value, series: [{ name: plan.value, values: plan.values }], labels: [plan.labels[0], t('query.result.chart_max', { n: Math.max(...plan.values) }), plan.labels.at(-1) ?? ''] });
  return ui.Breakdown({ title: plan.value, unit: plan.value, topN: CHART_TOP, rows: plan.labels.map((l, i) => ({ key: l, label: l || t('query.result.empty_value'), count: plan.values[i] })) });
}
