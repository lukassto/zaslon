import { h } from '../../lib/dom.js';
import { Icon } from '../icon/index.js';

/**
 * @typedef {object} IconButtonProps
 * @property {string} label Accessible name.
 * @property {import('../icon/icon.js').IconProps['name']} [icon]
 * @property {(e: MouseEvent) => void} [onClick]
 */

/**
 * @param {IconButtonProps} props
 * @returns {HTMLButtonElement}
 */
export function IconButton({ label, icon = 'close', onClick }) {
  return h('button', {
    class: 'z-iconbutton',
    attrs: { type: 'button', 'aria-label': label, title: label },
    on: onClick ? { click: /** @type {EventListener} */ (onClick) } : {},
  }, Icon({ name: icon }));
}
