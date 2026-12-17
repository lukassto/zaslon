import { h } from '../../lib/dom.js';

/**
 * @param {string} text
 * @returns {HTMLSpanElement}
 */
export function Signal(text) {
  return h('span', { class: 'z-signal', text });
}
