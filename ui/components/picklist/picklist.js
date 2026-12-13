import { h, toggleState } from '../../lib/dom.js';

/**
 * @typedef {object} PickItem
 * @property {string} id
 * @property {string} label
 * @property {Node} [lead] Leading mark such as a verdict chip.
 * @property {string} [aux] Small text before the end.
 * @property {string} [meta] Right aligned figure.
 * @property {Node} [action] Own control after the row, for example Delete.
 * @typedef {object} PicklistProps
 * @property {readonly PickItem[]} items
 * @property {string} [value] Selected id.
 * @property {boolean} [mono] Labels in the monospace face.
 * @property {string} [empty] Text for an empty list.
 * @property {(id: string) => void} onPick
 */

/**
 * A vertical list where one row can be picked.
 * @param {PicklistProps} props
 */
export function Picklist({ items, value, mono = false, empty = 'Nothing here.', onPick }) {
  let current = value;
  const el = h('div', { class: 'z-picklist', attrs: { role: 'listbox' } });
  /** @param {readonly PickItem[]} next */
  function render(next) {
    el.replaceChildren(...(next.length ? next : [h('div', { class: 'z-picklist__empty', text: empty })]).map((it) => (it instanceof Node ? it : row(it))));
  }
  /** @param {PickItem} it */
  function row(it) {
    const main = h('button', { class: 'z-picklist__main', data: { mono, state: it.id === current ? 'on' : undefined }, attrs: { type: 'button', role: 'option', 'aria-selected': String(it.id === current) }, on: { click: () => pick(it.id) } }, [
      it.lead ?? null,
      h('span', { class: 'z-picklist__label', text: it.label }),
      it.aux ? h('span', { class: 'z-picklist__aux', text: it.aux }) : null,
      it.meta ? h('span', { class: 'z-picklist__meta', data: { num: true }, text: it.meta }) : null,
    ]);
    return h('div', { class: 'z-picklist__item', data: { id: it.id } }, [main, it.action ?? null]);
  }
  /** @param {string} id */
  function pick(id) {
    current = id;
    for (const b of el.querySelectorAll('.z-picklist__main')) {
      const on = b.parentElement?.getAttribute('data-id') === id;
      toggleState(/** @type {HTMLElement} */ (b), 'on', on);
      b.setAttribute('aria-selected', String(on));
    }
    onPick(id);
  }
  render(items);
  return { el, set: render, select: (/** @type {string} */ id) => pick(id) };
}
