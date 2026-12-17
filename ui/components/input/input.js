import { h } from '../../lib/dom.js';

export const KINDS = Object.freeze({ text: 1, search: 1, textarea: 1, select: 1, code: 1, command: 1, secret: 1 });
/** Native input type per kind; the others are plain text. */
const TYPES = /** @type {Record<string, string>} */ ({ search: 'search', secret: 'password' });
export const SIZES = Object.freeze({ sm: 1, md: 1, lg: 1 });

/**
 * @typedef {object} InputProps
 * @property {keyof typeof KINDS} [kind]
 * @property {keyof typeof SIZES} [size] `secret` hides what is typed, as a password field does, for a value that acts like one but is not a credential the page may never hold. `sm` is the compact control of toolbars; `lg` the one big field of a page, such as Search. A `command` is a monospace field for a shell command that grows with its text.
 * @property {string} label Accessible name.
 * @property {string} [value]
 * @property {string} [placeholder]
 * @property {readonly (string | { value: string, label: string })[]} [options] Choices of a select: a string is its own label.
 * @property {number} [maxLength]
 * @property {(value: string) => void} [onInput]
 */

/**
 * @param {InputProps} props
 * @returns {HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement}
 */
export function Input({ kind = 'text', size = 'md', label, value = '', placeholder, options = [], maxLength, onInput }) {
  const common = { class: 'z-input', data: { kind, size }, attrs: { 'aria-label': label, placeholder, autocomplete: 'off', spellcheck: 'false' } };
  const el = kind === 'select' ? select(common, options, value) : kind === 'textarea' || kind === 'command' ? area(common, value) : line(common, kind, value, maxLength);
  if (onInput) el.addEventListener(kind === 'select' ? 'change' : 'input', () => onInput(el.value));
  return el;
}

/** @param {object} common @param {NonNullable<InputProps['options']>} options @param {string} value */
function select(common, options, value) {
  return h('select', common, options.map((o) => {
    const { value: v, label } = typeof o === 'string' ? { value: o, label: o } : o;
    return h('option', { text: label, attrs: { value: v, selected: v === value } });
  }));
}

/** @param {object} common @param {string} value */
function area(common, value) {
  const el = h('textarea', common);
  el.value = value;
  return el;
}

/** @param {{ attrs: Record<string, string | undefined> }} common @param {string} kind @param {string} value @param {number | undefined} maxLength */
function line(common, kind, value, maxLength) {
  const el = h('input', { ...common, attrs: { ...common.attrs, type: TYPES[kind] ?? 'text', maxlength: maxLength, inputmode: kind === 'code' ? 'numeric' : undefined } });
  el.value = value;
  return el;
}
