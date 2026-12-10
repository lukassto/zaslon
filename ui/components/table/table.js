import { h } from '../../lib/dom.js';

/**
 * @typedef {object} TableProps
 * @property {readonly string[]} columns
 * @property {readonly { cells: readonly (Node | string)[], loosened?: boolean }[]} rows
 */

/**
 * @param {TableProps} props
 * @returns {HTMLTableElement}
 */
export function Table({ columns, rows }) {
  return h('table', { class: 'z-table' }, [
    h('thead', {}, h('tr', {}, columns.map((c) => h('th', { text: c, attrs: { scope: 'col' } })))),
    h('tbody', {}, rows.map((r) => h('tr', { data: { state: r.loosened ? 'loosened' : undefined } }, r.cells.map((c, i) => h('td', { attrs: { 'data-label': columns[i] } }, c))))),
  ]);
}
