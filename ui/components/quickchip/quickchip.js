import { h, toggleState } from '../../lib/dom.js';

/**
 * @typedef {object} QuickchipProps
 * @property {string} label
 * @property {boolean} [pressed] Makes the chip a toggle.
 * @property {boolean} [removable] Ends the label with a cross: the chip is an active filter that a press removes.
 * @property {string} [title] Tooltip.
 * @property {(e: MouseEvent) => void} [onClick]
 */

/**
 * A small pill button: an example prompt, or a filter toggle when `pressed` is given.
 * @param {QuickchipProps} props
 * @returns {HTMLButtonElement}
 */
export function Quickchip({ label, pressed, removable = false, title, onClick }) {
  const el = h('button', { class: 'z-quickchip', attrs: { type: 'button', title, 'aria-pressed': pressed === undefined ? undefined : String(pressed) }, text: removable ? undefined : label, on: { click: /** @type {EventListener} */ (onClick ?? (() => {})) } }, removable ? [label, h('span', { attrs: { 'aria-hidden': 'true' }, text: ' ×' })] : undefined);
  if (pressed !== undefined) {
    toggleState(el, 'on', pressed);
    el.addEventListener('click', () => {
      const next = el.getAttribute('aria-pressed') !== 'true';
      el.setAttribute('aria-pressed', String(next));
      toggleState(el, 'on', next);
    });
  }
  return el;
}
