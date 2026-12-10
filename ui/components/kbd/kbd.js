import { h } from '../../lib/dom.js';

/**
 * @param {string} text
 * @returns {HTMLElement}
 */
export function Kbd(text) {
  return h('kbd', { class: 'z-kbd', text });
}
