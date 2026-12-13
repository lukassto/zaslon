import { h } from '../../lib/dom.js';
import { Spacer } from '../spacer/index.js';

export const VARIANTS = Object.freeze({ page: 1, box: 1 });

/**
 * @typedef {object} CardProps
 * @property {keyof typeof VARIANTS} [variant] `box` is a small caption block inside a page, such as the facts of one suggestion.
 * @property {string} title
 * @property {Node | string} body
 * @property {Node} [actions] Right side of the header.
 */

/**
 * @param {CardProps} props
 * @returns {HTMLElement}
 */
export function Card({ title, body, actions, variant = 'page' }) {
  return h('section', { class: 'z-card', data: { variant } }, [
    h('header', { class: 'z-card__header' }, [h('h2', { text: title }), Spacer(), actions]),
    h('div', { class: 'z-card__body' }, body),
  ]);
}
