import { h } from '../../lib/dom.js';

/**
 * @typedef {object} FormRowProps
 * @property {string} label
 * @property {string} [hint]
 * @property {Node | string} control
 * @property {boolean} [narrow] Short control, for numbers.
 */

/**
 * @param {FormRowProps} props
 * @returns {HTMLDivElement}
 */
export function FormRow({ label, hint, control, narrow = false }) {
  if (narrow && control instanceof Element) control.classList.add('z-formrow__number');
  return h('div', { class: 'z-formrow' }, [h('div', { class: 'z-formrow__label' }, [h('b', { text: label }), hint ? h('span', { text: hint }) : null]), control]);
}

/**
 * @param {{ title: string, rows: readonly Node[], sub?: boolean }} props `sub` is a section under a heading of its own, so its title is smaller.
 * @returns {HTMLElement}
 */
export function FormSection({ title, rows, sub = false }) {
  return h('section', { class: 'z-formrow__section', data: { sub } }, [h('h3', { text: title }), rows]);
}

/**
 * @param {string} text
 * @returns {HTMLSpanElement}
 */
export function FormStatic(text) {
  return h('span', { class: 'z-formrow__static', data: { mono: true }, text });
}

/**
 * @param {readonly Node[]} sections
 * @returns {HTMLDivElement}
 */
export function Form(sections) {
  return h('div', { class: 'z-formrow__form' }, sections);
}
