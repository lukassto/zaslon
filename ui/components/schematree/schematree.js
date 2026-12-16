import { h, toggleState } from '../../lib/dom.js';

/**
 * @typedef {object} SchemaView
 * @property {string} name
 * @property {string} note
 * @property {readonly (string | { name: string, hint: string })[]} columns A column is its name, or its name with a short hint such as its type.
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
    const cols = h('div', { class: 'z-schematree__cols' }, [
      v.note ? h('p', { class: 'z-schematree__note', text: v.note }) : null,
      ...v.columns.map((c) => {
        const { name, hint } = typeof c === 'string' ? { name: c, hint: '' } : c;
        return h('button', { class: 'z-schematree__col', attrs: { type: 'button' }, on: { click: () => onInsert(name) } }, [name, hint ? h('span', { class: 'z-schematree__hint', text: hint }) : null]);
      }),
    ]);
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
