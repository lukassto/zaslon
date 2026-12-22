import { h } from '../../lib/dom.js';

export const TONES = Object.freeze({ default: 1, dim: 1, note: 1, ok: 1, warn: 1, bad: 1, accent: 1 });
export const TAGS = Object.freeze({ span: 1, p: 1, code: 1, h3: 1 });

/**
 * @typedef {object} TextProps
 * @property {string} text
 * @property {keyof typeof TONES} [tone]
 * @property {keyof typeof TAGS} [as]
 * @property {boolean} [mono]
 * @property {boolean} [num] Tabular numerals.
 */

/**
 * @param {TextProps} props
 * @returns {HTMLElement}
 */
export function Text({ text, tone = 'default', as = 'span', mono = false, num = false }) {
  return h(as, { class: 'z-text', data: { tone, mono, num, as }, text });
}
