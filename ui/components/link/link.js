import { h } from '../../lib/dom.js';

export const VARIANTS = Object.freeze({ default: 1, quiet: 1 });
/** Keeps the opened page from reaching back to this one or learning where the person came from. */
const EXTERNAL = Object.freeze({ target: '_blank', rel: ['noopener', 'noreferrer'].join(' ') });

/**
 * @typedef {object} LinkProps
 * @property {string} label
 * @property {keyof typeof VARIANTS} [variant]
 * @property {string} [href] In-app route such as `#/rules`. Without it the link is a button.
 * @property {boolean} [external] The `href` is a web address: it opens in a new tab without a referrer or an opener.
 * @property {(e: MouseEvent) => void} [onClick]
 */

/**
 * @param {LinkProps} props
 * @returns {HTMLElement}
 */
export function Link({ label, variant = 'default', href, external = false, onClick }) {
  const on = onClick ? { click: /** @type {EventListener} */ (onClick) } : undefined;
  if (href) return h('a', { class: 'z-link', data: { variant }, attrs: external ? { href, ...EXTERNAL } : { href }, text: label, on });
  return h('button', { class: 'z-link', data: { variant }, attrs: { type: 'button' }, text: label, on });
}
