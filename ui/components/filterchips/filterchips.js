import { clear, h } from '../../lib/dom.js';

/**
 * @typedef {object} FilterChipsProps
 * @property {(id: string) => void} onRemove Called with the id of the chip that was pressed.
 */

/**
 * The active filters as removable chips. Empty, it takes no space.
 * @param {FilterChipsProps} props
 */
export function FilterChips({ onRemove }) {
  const el = h('div', { class: 'z-filterchips' });
  return {
    el,
    /** @param {readonly { id: string, label: string }[]} items */
    update(items) {
      clear(el);
      for (const item of items) {
        el.appendChild(h('button', { class: 'z-filterchips__chip', attrs: { type: 'button', title: 'Remove filter' }, on: { click: () => onRemove(item.id) } }, [item.label, h('span', { attrs: { 'aria-hidden': 'true' }, text: ' ×' })]));
      }
    },
  };
}
