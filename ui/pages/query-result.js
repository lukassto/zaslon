import { ui } from '../index.js';
import { toCsv, toRecords, pickChart } from '../lib/sql.js';
import { formatAbs } from '../lib/format.js';
import { t } from '../lib/i18n.js';

const TIME_COLUMNS = new Set(['ts', 'created', 'expires', 'started', 'last_seen']);
const VERDICT_COLUMNS = new Set(['verdict', 'base_verdict']);
const CHART_TOP = 4;

/** @param {string} name @param {boolean} numeric @returns {import('../components/datagrid/datagrid.js').Column} */
function columnOf(name, numeric) {
  if (VERDICT_COLUMNS.has(name)) return { key: name, render: (v) => (['allow', 'ask', 'deny'].includes(v) ? ui.Chip({ verdict: v }) : String(v ?? '')) };
  if (TIME_COLUMNS.has(name) && numeric) return { key: name, numeric, render: (v) => (typeof v === 'number' ? formatAbs(v) : String(v ?? '')) };
  return { key: name, numeric };
}

/** @param {boolean} on @returns {string} The words of the chart switch. */
const chartLabel = (on) => t('query.result.chart', { state: on ? 'on' : 'off' });

/**
 * A query result: automatic chart, sortable grid with row selection, CSV export and "Draft a rule from rows".
 * @param {{ columns: string[], rows: any[][], truncated: boolean, elapsed_ms: number }} result
 * @param {{ maxRows: number, download: (name: string, text: string, mime: string) => void, toast: (message: string) => void, onDraft: (records: Record<string, unknown>[]) => void }} io
 * @returns {HTMLElement}
 */
export function resultView(result, { maxRows, download, toast, onDraft }) {
  let chartOn = true;
  const records = toRecords(result.columns, result.rows);
  const grid = ui.Datagrid({ selectable: true, rows: records, columns: result.columns.map((c, i) => columnOf(c, result.rows.length > 0 && result.rows.every((r) => typeof r[i] === 'number'))) });
  const plan = pickChart(result.columns, result.rows);
  const chartHost = ui.Stack({ children: [] });
  const paintChart = () => chartHost.replaceChildren(...(chartOn && plan ? [chartOf(plan)] : []));
  const chosen = () => (grid.selected().length ? grid.selected() : grid.sortedRows());
  const count = t('query.result.count', { rows: result.rows.length, truncated: String(result.truncated), max: maxRows, ms: result.elapsed_ms });
  const foot = ui.Stack({ dir: 'row', gap: 'sm', children: [
    ui.Text({ text: count, tone: 'dim', num: true }), ui.Spacer(),
    ui.Button({ label: chartLabel(chartOn), size: 'sm', onClick: (e) => { chartOn = !chartOn; /** @type {HTMLElement} */ (e.currentTarget).textContent = chartLabel(chartOn); paintChart(); } }),
    ui.Button({ label: t('query.result.export'), size: 'sm', onClick: () => {
      const rows = chosen();
      download('zaslon-query.csv', toCsv(result.columns, rows.map((r) => result.columns.map((c) => r[c]))), 'text/csv');
      toast(t('query.result.exported', { n: rows.length }));
    } }),
    ui.Button({ label: t('query.result.draft'), variant: 'primary', size: 'sm', onClick: () => onDraft(chosen()) }),
  ] });
  paintChart();
  return ui.Stack({ gap: 'sm', children: [chartHost, grid.el, foot] });
}

/** @param {NonNullable<ReturnType<typeof pickChart>>} plan */
function chartOf(plan) {
  if (plan.kind === 'line') return ui.Chart({ title: t('query.result.chart_per', { value: plan.value, label: plan.label }), series: [{ name: plan.value, values: plan.values }], labels: [plan.labels[0], t('query.result.chart_max', { n: Math.max(...plan.values) }), plan.labels.at(-1) ?? ''] });
  return ui.Breakdown({ title: t('query.result.chart_by', { value: plan.value, label: plan.label }), unit: plan.value, topN: CHART_TOP, rows: plan.labels.map((l, i) => ({ key: l, label: l || t('query.result.empty_value'), count: plan.values[i] })) });
}
