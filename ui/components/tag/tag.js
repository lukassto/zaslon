import { h } from '../../lib/dom.js';

/**
 * @param {string} text
 * @param {{ mono?: boolean }} [opts] `mono` is a quiet badge for a value such as an address, a path or a name of a check.
 * @returns {HTMLSpanElement}
 */
export function Tag(text, { mono = false } = {}) {
  return h('span', { class: 'z-tag', data: { mono }, text });
}
