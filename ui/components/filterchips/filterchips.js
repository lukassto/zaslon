import { t } from '../../lib/i18n.js';
import { clear, h } from '../../lib/dom.js';
import { Quickchip } from '../quickchip/index.js';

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
        el.appendChild(Quickchip({ label: item.label, removable: true, title: t('filterchips.remove'), onClick: () => onRemove(item.id) }));
      }
    },
  };
}
