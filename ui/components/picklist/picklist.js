import { t } from '../../lib/i18n.js';
import { h, toggleState } from '../../lib/dom.js';

export const SIZES = Object.freeze({ md: 1, lg: 1 });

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
 * @property {keyof typeof SIZES} [size] `lg` is the tall list beside a detail pane.
 * @property {string} [empty] Text for an empty list.
 * @property {string} [metaLabel] Header over the right aligned figures; without it the list has no header row.
 * @property {(id: string) => void} onPick
 */

/**
 * A vertical list where one row can be picked.
 * @param {PicklistProps} props
 */
export function Picklist({ items, value, mono = false, size = 'md', empty = t('picklist.empty'), metaLabel, onPick }) {
  let current = value;
  const el = h('div', { class: 'z-picklist', data: { size }, attrs: { role: 'listbox' } });
  /** @param {readonly PickItem[]} next */
  function render(next) {
    const head = metaLabel && next.length ? [h('div', { class: 'z-picklist__head', text: metaLabel })] : [];
    el.replaceChildren(...head, ...(next.length ? next : [h('div', { class: 'z-picklist__empty', text: empty })]).map((it) => (it instanceof Node ? it : row(it))));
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
