import { h } from '../../lib/dom.js';

export const KINDS = Object.freeze({ text: 1, textarea: 1, select: 1, code: 1 });
export const SIZES = Object.freeze({ md: 1, lg: 1 });

/**
 * @typedef {object} InputProps
 * @property {keyof typeof KINDS} [kind]
 * @property {keyof typeof SIZES} [size] `lg` for the one big field of a page, such as Search.
 * @property {string} label Accessible name.
 * @property {string} [value]
 * @property {string} [placeholder]
 * @property {readonly string[]} [options] Choices of a select.
 * @property {number} [maxLength]
 * @property {(value: string) => void} [onInput]
 */

/**
 * @param {InputProps} props
 * @returns {HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement}
 */
export function Input({ kind = 'text', size = 'md', label, value = '', placeholder, options = [], maxLength, onInput }) {
  const common = { class: 'z-input', data: { kind, size }, attrs: { 'aria-label': label, placeholder, autocomplete: 'off', spellcheck: 'false' } };
  /** @type {HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement} */
  let el;
  if (kind === 'select') {
    el = h('select', common, options.map((o) => h('option', { text: o, attrs: { value: o, selected: o === value } })));
  } else if (kind === 'textarea') {
    el = h('textarea', common);
    el.value = value;
  } else {
    el = h('input', { ...common, attrs: { ...common.attrs, type: 'text', maxlength: maxLength, inputmode: kind === 'code' ? 'numeric' : undefined } });
    el.value = value;
  }
  if (onInput) el.addEventListener(kind === 'select' ? 'change' : 'input', () => onInput(el.value));
  return el;
}
