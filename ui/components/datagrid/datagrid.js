import { t } from '../../lib/i18n.js';
import { h } from '../../lib/dom.js';

/**
 * @typedef {object} Column
 * @property {string} key
 * @property {string} [label] Defaults to the key.
 * @property {boolean} [numeric] Right aligned, tabular figures.
 * @property {boolean} [mono] The header is set in monospace, for a name that is code (a SQL column).
 * @property {(value: any, row: Record<string, any>) => Node | string} [render] Cell content; the default shows the value as text and `null` for a missing one.
 * @typedef {object} DatagridProps
 * @property {readonly Column[]} columns
 * @property {readonly Record<string, any>[]} rows
 * @property {boolean} [selectable] Adds a checkbox column.
 * @property {(rows: Record<string, any>[]) => void} [onSelect]
 */

/** @param {unknown} a @param {unknown} b */
const compare = (a, b) => (/** @type {any} */ (a) < /** @type {any} */ (b) ? -1 : /** @type {any} */ (a) > /** @type {any} */ (b) ? 1 : 0);

/**
 * Results grid: sortable columns, optional row selection, a sticky header inside a scroll box.
 * @param {DatagridProps} props
 */
export function Datagrid({ columns, rows, selectable = false, onSelect }) {
  let sortKey = '';
  let desc = false;
  /** @type {Set<Record<string, any>>} */
  const picked = new Set();
  const head = h('tr');
  const body = h('tbody');
  const all = h('input', { attrs: { type: 'checkbox', 'aria-label': t('datagrid.select_all') } });
  const el = h('div', { class: 'z-datagrid' }, h('table', { class: 'z-datagrid__table' }, [h('thead', {}, head), body]));

  const notify = () => onSelect?.([...picked]);
  const cell = (/** @type {Column} */ c, /** @type {Record<string, any>} */ row) => {
    const v = row[c.key];
    const content = c.render ? c.render(v, row) : v === null || v === undefined || v === '' ? h('span', { class: 'z-datagrid__null', text: v === '' ? '' : t('datagrid.null') }) : String(v);
    return h('td', { data: { num: c.numeric } }, content);
  };
  const sorted = () => (sortKey ? [...rows].sort((a, b) => compare(a[sortKey], b[sortKey]) * (desc ? -1 : 1)) : [...rows]);
  const paintBody = () => {
    body.replaceChildren(...sorted().map((row) => {
      const box = h('input', { attrs: { type: 'checkbox', 'aria-label': t('datagrid.select_row') } });
      box.checked = picked.has(row);
      box.addEventListener('change', () => {
        if (box.checked) picked.add(row);
        else picked.delete(row);
        paintBody();
        notify();
      });
      return h('tr', { data: { state: picked.has(row) ? 'sel' : undefined } }, [selectable ? h('td', { class: 'z-datagrid__cb' }, box) : null, columns.map((c) => cell(c, row))]);
    }));
    all.checked = rows.length > 0 && picked.size === rows.length;
  };
  const paintHead = () => {
    head.replaceChildren(
      ...(selectable ? [h('th', { class: 'z-datagrid__cb' }, all)] : []),
      ...columns.map((c) => h('th', { attrs: { 'aria-sort': sortKey === c.key ? (desc ? 'descending' : 'ascending') : 'none' }, data: { num: c.numeric } }, h('button', {
        class: 'z-datagrid__sort',
        data: { mono: c.mono },
        attrs: { type: 'button' },
        on: { click: () => { desc = sortKey === c.key ? !desc : false; sortKey = c.key; paintHead(); paintBody(); } },
      }, [c.label ?? c.key, sortKey === c.key ? (desc ? ' ▾' : ' ▴') : '']))),
    );
  };
  all.addEventListener('change', () => {
    picked.clear();
    if (all.checked) for (const r of rows) picked.add(r);
    paintBody();
    notify();
  });
  paintHead();
  paintBody();
  return { el, selected: () => [...picked], sortedRows: sorted };
}
