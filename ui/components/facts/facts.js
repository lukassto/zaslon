import { h } from '../../lib/dom.js';

/**
 * @typedef {object} FactsProps
 * @property {readonly (readonly [string, import('../../lib/dom.js').Child])[]} rows Label and value; a value can be a node.
 */

/**
 * Label and value pairs as a definition list.
 * @param {FactsProps} props
 * @returns {HTMLDListElement}
 */
export function Facts({ rows }) {
  return h('dl', { class: 'z-facts' }, rows.map(([k, v]) => [h('dt', { text: k }), h('dd', {}, v)]));
}
