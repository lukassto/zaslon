import { h } from '../../lib/dom.js';

/**
 * @typedef {object} CheckProps
 * @property {string} label
 * @property {boolean} [checked]
 * @property {(checked: boolean) => void} [onChange]
 */

/**
 * @param {CheckProps} props
 * @returns {HTMLLabelElement}
 */
export function Check({ label, checked = false, onChange }) {
  const box = h('input', { attrs: { type: 'checkbox' } });
  box.checked = checked;
  if (onChange) box.addEventListener('change', () => onChange(box.checked));
  return h('label', { class: 'z-check' }, [box, h('span', { text: label })]);
}
