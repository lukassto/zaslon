import { h } from '../../lib/dom.js';

/**
 * @typedef {object} EmptyProps
 * @property {string} text
 * @property {Node} [action]
 */

/**
 * @param {EmptyProps} props
 * @returns {HTMLDivElement}
 */
export function Empty({ text, action }) {
  return h('div', { class: 'z-empty' }, [h('span', { text }), action]);
}
