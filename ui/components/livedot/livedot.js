import { h } from '../../lib/dom.js';

export const VARIANTS = Object.freeze({ live: 1, off: 1, warn: 1, ok: 1, fail: 1 });

/**
 * `live` pulses (a stream is open); `ok`, `warn` and `fail` are the doctor result as a still dot.
 * @param {{ variant?: keyof typeof VARIANTS }} [props]
 * @returns {HTMLSpanElement}
 */
export function LiveDot({ variant = 'live' } = {}) {
  return h('span', { class: 'z-livedot', data: { variant } });
}
