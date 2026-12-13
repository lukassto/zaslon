import { h } from '../../lib/dom.js';

export const VARIANTS = Object.freeze({ plain: 1, boxed: 1 });

/**
 * @typedef {object} FactsProps
 * @property {readonly (readonly [string, import('../../lib/dom.js').Child])[]} rows Label and value; a value can be a node.
 * @property {keyof typeof VARIANTS} [variant] `boxed` frames the list as a block of its own.
 */

/**
 * Label and value pairs as a definition list.
 * @param {FactsProps} props
 * @returns {HTMLDListElement}
 */
export function Facts({ rows, variant = 'plain' }) {
  return h('dl', { class: 'z-facts', data: { variant } }, rows.map(([k, v]) => [h('dt', { text: k }), h('dd', {}, v)]));
}
