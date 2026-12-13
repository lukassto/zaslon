import { ui } from '../index.js';
import { toCsv, toRecords, pickChart } from '../lib/sql.js';
import { formatAbs } from '../lib/format.js';

const TIME_COLUMNS = new Set(['ts', 'created', 'expires', 'started', 'last_seen']);
const VERDICT_COLUMNS = new Set(['verdict', 'base_verdict']);
const CHART_TOP = 4;

/** @param {string} name @param {boolean} numeric @returns {import('../components/datagrid/datagrid.js').Column} */
function columnOf(name, numeric) {
  if (VERDICT_COLUMNS.has(name)) return { key: name, render: (v) => (['allow', 'ask', 'deny'].includes(v) ? ui.Chip({ verdict: v }) : String(v ?? '')) };
  if (TIME_COLUMNS.has(name) && numeric) return { key: name, numeric, render: (v) => (typeof v === 'number' ? formatAbs(v) : String(v ?? '')) };
  return { key: name, numeric };
}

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
  const count = `${result.rows.length} row${result.rows.length === 1 ? '' : 's'}${result.truncated ? ` of more than ${maxRows} (limit)` : ''} in ${result.elapsed_ms} ms`;
  const foot = ui.Stack({ dir: 'row', gap: 'sm', children: [
    ui.Text({ text: count, tone: 'dim', num: true }), ui.Spacer(),
    ui.Button({ label: 'Chart: auto', size: 'sm', onClick: (e) => { chartOn = !chartOn; /** @type {HTMLElement} */ (e.currentTarget).textContent = `Chart: ${chartOn ? 'auto' : 'off'}`; paintChart(); } }),
    ui.Button({ label: 'Export CSV', size: 'sm', onClick: () => {
      const rows = chosen();
      download('zaslon-query.csv', toCsv(result.columns, rows.map((r) => result.columns.map((c) => r[c]))), 'text/csv');
      toast(`Exported ${rows.length} rows (a download, nothing written to state)`);
    } }),
    ui.Button({ label: 'Draft a rule from these rows', variant: 'primary', size: 'sm', onClick: () => onDraft(chosen()) }),
  ] });
  paintChart();
  return ui.Stack({ gap: 'sm', children: [chartHost, grid.el, foot] });
}

/** @param {NonNullable<ReturnType<typeof pickChart>>} plan */
function chartOf(plan) {
  if (plan.kind === 'line') return ui.Chart({ title: `${plan.value} per ${plan.label}`, series: [{ name: plan.value, values: plan.values }], labels: [plan.labels[0], `max ${Math.max(...plan.values)}`, plan.labels.at(-1) ?? ''] });
  return ui.Breakdown({ title: `${plan.value} by ${plan.label}`, unit: plan.value, topN: CHART_TOP, rows: plan.labels.map((l, i) => ({ key: l, label: l || '(empty)', count: plan.values[i] })) });
}
