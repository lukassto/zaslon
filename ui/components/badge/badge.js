import { h } from '../../lib/dom.js';

export const TONES = Object.freeze({ human: 1, quiet: 1 });

/**
 * A count in the tail of a navigation entry. `human` is the one place the lime colour is allowed: decisions that wait
 * for a person. `quiet` is plain mono text for every other count.
 * @param {number | string} count
 * @param {{ tone?: keyof typeof TONES }} [options]
 * @returns {HTMLElement} Hidden when the count is empty or zero.
 */
export function Badge(count, { tone = 'human' } = {}) {
  const el = h('b', { class: 'z-badge', data: { tone }, text: count ? String(count) : '' });
  el.hidden = !count;
  return el;
}
