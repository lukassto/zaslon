import { h } from '../../lib/dom.js';

/**
 * @param {readonly (Node | string)[]} items
 * @returns {HTMLUListElement}
 */
export function Bullets(items) {
  return h('ul', { class: 'z-bullets' }, items.map((i) => h('li', {}, i)));
}
