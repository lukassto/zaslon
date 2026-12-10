import { h } from '../../lib/dom.js';

/**
 * @typedef {object} StatsProps
 * @property {readonly Node[]} items Each item is wrapped in a span.
 * @property {Node} [by] Full-width breakdown below the items.
 */

/**
 * @param {StatsProps} props
 * @returns {HTMLDivElement}
 */
export function Stats({ items, by }) {
  return h('div', { class: 'z-stats', data: { num: true } }, [items.map((n) => h('span', {}, n)), by ? h('span', { class: 'z-stats__by' }, by) : null]);
}
