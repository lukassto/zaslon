import { h } from '../../lib/dom.js';

/** @returns {HTMLSpanElement} Takes the free space of a flex row. */
export function Spacer() {
  return h('span', { class: 'z-spacer' });
}
