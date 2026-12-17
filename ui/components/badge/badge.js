import { h } from '../../lib/dom.js';

/**
 * @param {number | string} count
 * @returns {HTMLElement} Hidden when the count is empty or zero.
 */
export function Badge(count) {
  const el = h('b', { class: 'z-badge', text: count ? String(count) : '' });
  el.hidden = !count;
  return el;
}
