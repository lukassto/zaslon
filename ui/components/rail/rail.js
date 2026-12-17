import { t } from '../../lib/i18n.js';
import { clear, h, toggleState } from '../../lib/dom.js';

export const STATES = Object.freeze({ approve: 1, dismiss: 1, later: 1 });

/**
 * @typedef {object} RailItem
 * @property {string} id
 * @property {string} title
 * @property {keyof typeof STATES} [state] How the item was resolved.
 */

/**
 * Progress rail: one dot per item, marked as it is resolved.
 * @returns {{ el: HTMLOListElement, update: (items: readonly RailItem[], currentId: string | null) => void }}
 */
export function Rail() {
  const el = h('ol', { class: 'z-rail', attrs: { 'aria-label': t('rail.progress') } });
  return {
    el,
    update(items, currentId) {
      clear(el);
      for (const item of items) {
        const li = h('li', { class: 'z-rail__item', attrs: { title: item.title + (item.state ? ` (${item.state})` : '') } }, h('i', { class: 'z-rail__dot' }));
        toggleState(li, 'current', item.id === currentId);
        if (item.state) toggleState(li, item.state, true);
        el.appendChild(li);
      }
    },
  };
}
