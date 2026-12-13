import { h } from '../../lib/dom.js';

export const VARIANTS = Object.freeze({ dry: 1, readonly: 1, current: 1, grace: 1 });

/**
 * @typedef {object} PillProps
 * @property {keyof typeof VARIANTS} variant
 * @property {string} text
 * @property {string} [title] Tooltip.
 * @property {(e: MouseEvent) => void} [onClick] Makes the pill a button (the grace chip ends the confirmation).
 */

/**
 * @param {PillProps} props
 * @returns {HTMLElement}
 */
export function Pill({ variant, text, title, onClick }) {
  if (!onClick) return h('span', { class: 'z-pill', data: { variant }, attrs: { title }, text });
  return h('button', { class: 'z-pill', data: { variant }, attrs: { type: 'button', title }, text, on: { click: /** @type {EventListener} */ (onClick) } });
}
