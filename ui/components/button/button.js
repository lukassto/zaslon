import { h } from '../../lib/dom.js';
import { writeGate } from '../../lib/writegate.js';
import { Icon } from '../icon/index.js';
import { Kbd } from '../kbd/index.js';

export const VARIANTS = Object.freeze({ primary: 1, secondary: 1, ghost: 1, danger: 1 });
export const SIZES = Object.freeze({ md: 1, sm: 1 });

/**
 * @typedef {object} ButtonProps
 * @property {string} label
 * @property {keyof typeof VARIANTS} [variant] One `primary` per view; `ghost` for the quiet ones; `danger` outlines in the deny colour.
 * @property {keyof typeof SIZES} [size]
 * @property {(e: MouseEvent) => void} [onClick]
 * @property {boolean} [write] Marks a write action. While changes are off a click opens the "Changes are off" dialog, and the action resumes once they are on.
 * @property {boolean} [disabled]
 * @property {boolean} [loading] Shows a spinner and ignores clicks, for a request in flight.
 * @property {boolean} [fill] Adds the part a caller fills over time (the lock of a confirm, the arming of a card); a parent block animates it.
 * @property {import('../icon/icon.js').IconProps['name']} [icon]
 * @property {string} [kbd] Shortcut hint.
 * @property {string} [href] Makes the button a download link; `onClick` may still set the address just before it is followed.
 * @property {string} [download] File name offered for `href`.
 */

/**
 * @param {ButtonProps} props
 * @returns {HTMLButtonElement} An anchor when `href` is given; callers treat it as a button.
 */
export function Button(props) {
  const { variant = 'secondary', size = 'md', onClick, write = false, href } = props;
  const el = h(href ? 'a' : 'button', {
    class: 'z-button',
    data: { variant, size, write, state: props.loading ? 'loading' : undefined },
    attrs: attrsOf(props),
    on: onClick || write ? { click: /** @type {EventListener} */ (clickHandler(write, onClick)) } : {},
  }, parts(props));
  return /** @type {HTMLButtonElement} */ (el);
}

/** @param {ButtonProps} p */
function attrsOf({ href, download, disabled = false, loading = false }) {
  return href ? { href, download } : { type: 'button', disabled, 'aria-busy': loading ? 'true' : undefined };
}

/**
 * @param {boolean} write
 * @param {ButtonProps['onClick']} onClick
 * @returns {(e: MouseEvent) => void}
 */
function clickHandler(write, onClick) {
  return (e) => {
    const gate = write ? writeGate() : null;
    if (gate && !gate.armed()) {
      e.preventDefault();
      gate.need(() => onClick?.(e));
      return;
    }
    onClick?.(e);
  };
}

/** @param {Pick<ButtonProps, 'label' | 'fill' | 'icon' | 'kbd'>} p */
function parts({ label, fill = false, icon, kbd }) {
  return [fill ? h('span', { class: 'z-button__fill' }) : null, icon ? Icon({ name: icon }) : null, h('span', { class: 'z-button__label', text: label }), kbd ? Kbd(kbd) : null];
}
