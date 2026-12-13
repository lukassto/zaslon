import { h } from '../../lib/dom.js';

/**
 * A small uppercase label above a group of rows.
 * @param {{ text: string }} props
 * @returns {HTMLHeadingElement}
 */
export function Heading({ text }) {
  return h('h4', { class: 'z-heading', text });
}
