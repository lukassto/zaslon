import { h } from '../../lib/dom.js';

export const TONES = Object.freeze({ warn: 1 });

/**
 * @param {string} text
 * @param {{ mono?: boolean, tone?: keyof typeof TONES }} [opts] `mono` is a quiet badge for a value such as an address, a path or a name of a check. `warn` marks a state that needs a look, such as a tainted session; it is the only tone, so a list stays calm.
 * @returns {HTMLSpanElement}
 */
export function Tag(text, { mono = false, tone } = {}) {
  return h('span', { class: 'z-tag', data: { mono, tone }, text });
}
