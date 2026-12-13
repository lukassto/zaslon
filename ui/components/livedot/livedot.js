import { h } from '../../lib/dom.js';

export const VARIANTS = Object.freeze({ live: 1, off: 1, warn: 1 });

/**
 * @param {{ variant?: keyof typeof VARIANTS }} [props]
 * @returns {HTMLSpanElement}
 */
export function LiveDot({ variant = 'live' } = {}) {
  return h('span', { class: 'z-livedot', data: { variant } });
}
