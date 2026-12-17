import { h } from '../../lib/dom.js';

/**
 * @typedef {object} SwitchProps
 * @property {string} label Accessible name.
 * @property {boolean} [checked]
 * @property {(checked: boolean) => void} [onChange]
 */

/**
 * @param {SwitchProps} props
 * @returns {{ el: HTMLButtonElement, set: (checked: boolean) => void, checked: () => boolean }}
 */
export function Switch({ label, checked = false, onChange }) {
  const el = h('button', { class: 'z-switch', attrs: { type: 'button', role: 'switch', 'aria-checked': String(checked), title: label, 'aria-label': label } }, h('span', { class: 'z-switch__knob' }));
  /** @param {boolean} value */
  const set = (value) => el.setAttribute('aria-checked', String(value));
  el.addEventListener('click', () => {
    const next = el.getAttribute('aria-checked') !== 'true';
    set(next);
    onChange?.(next);
  });
  return { el, set, checked: () => el.getAttribute('aria-checked') === 'true' };
}
