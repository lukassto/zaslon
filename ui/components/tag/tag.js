import { h } from '../../lib/dom.js';

/**
 * @param {string} text
 * @returns {HTMLSpanElement}
 */
export function Tag(text) {
  return h('span', { class: 'z-tag', text });
}
