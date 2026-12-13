import { h } from '../../lib/dom.js';
import { Icon } from '../icon/index.js';
import { Kbd } from '../kbd/index.js';

export const VARIANTS = Object.freeze({ default: 1, primary: 1, danger: 1 });
export const SIZES = Object.freeze({ md: 1, sm: 1 });

/**
 * @typedef {object} ButtonProps
 * @property {string} label
 * @property {keyof typeof VARIANTS} [variant]
 * @property {keyof typeof SIZES} [size]
 * @property {(e: MouseEvent) => void} [onClick]
 * @property {boolean} [write] Marks a write action: shown with a lock until changes are enabled.
 * @property {boolean} [disabled]
 * @property {import('../icon/icon.js').IconProps['name']} [icon]
 * @property {string} [kbd] Shortcut hint.
 * @property {string} [href] Makes the button a download link; `onClick` may still set the address just before it is followed.
 * @property {string} [download] File name offered for `href`.
 */

/**
 * @param {ButtonProps} props
 * @returns {HTMLButtonElement} An anchor when `href` is given; callers treat it as a button.
 */
export function Button({ label, variant = 'default', size = 'md', onClick, write = false, disabled = false, icon, kbd, href, download }) {
  const el = h(href ? 'a' : 'button', {
    class: 'z-button',
    data: { variant, size, write },
    attrs: href ? { href, download } : { type: 'button', disabled },
    on: onClick ? { click: /** @type {EventListener} */ (onClick) } : {},
  }, [icon ? Icon({ name: icon }) : null, label, kbd ? Kbd(kbd) : null]);
  return /** @type {HTMLButtonElement} */ (el);
}
