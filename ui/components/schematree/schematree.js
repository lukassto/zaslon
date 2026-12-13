import { h, toggleState } from '../../lib/dom.js';

/**
 * @typedef {object} SchemaView
 * @property {string} name
 * @property {string} note
 * @property {readonly string[]} columns
 * @typedef {object} SchematreeProps
 * @property {readonly SchemaView[]} views
 * @property {(text: string) => void} onInsert Called with a view or column name; a double click on a view inserts it.
 */

/**
 * The views of the search index and their columns.
 * @param {SchematreeProps} props
 * @returns {HTMLDivElement}
 */
export function Schematree({ views, onInsert }) {
  return h('div', { class: 'z-schematree' }, views.map((v) => {
    const cols = h('div', { class: 'z-schematree__cols' }, v.columns.map((c) => h('button', { class: 'z-schematree__col', attrs: { type: 'button' }, text: c, on: { click: () => onInsert(c) } })));
    cols.hidden = true;
    const view = h('button', { class: 'z-schematree__view', attrs: { type: 'button', title: v.note, 'aria-expanded': 'false' }, on: { dblclick: () => onInsert(v.name) } }, [
      h('span', { class: 'z-schematree__chevron', attrs: { 'aria-hidden': 'true' } }),
      v.name,
      h('span', { class: 'z-schematree__count', data: { num: true }, text: String(v.columns.length) }),
    ]);
    view.addEventListener('click', () => {
      cols.hidden = !cols.hidden;
      view.setAttribute('aria-expanded', String(!cols.hidden));
      toggleState(view, 'open', !cols.hidden);
    });
    return h('div', {}, [view, cols]);
  }));
}
