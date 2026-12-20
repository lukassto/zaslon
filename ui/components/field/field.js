import { h } from '../../lib/dom.js';

/**
 * @typedef {object} FieldProps
 * @property {string | Node} label
 * @property {Node} control A catalogue input, select or check.
 * @property {string} [hint]
 */

/**
 * @param {FieldProps} props
 * @returns {HTMLLabelElement}
 */
export function Field({ label, control, hint }) {
  return h('label', { class: 'z-field' }, [h('span', {}, [label]), control, hint ? h('small', { text: hint }) : null]);
}
