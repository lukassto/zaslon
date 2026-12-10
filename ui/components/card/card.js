import { h } from '../../lib/dom.js';
import { Spacer } from '../spacer/index.js';

/**
 * @typedef {object} CardProps
 * @property {string} title
 * @property {Node | string} body
 * @property {Node} [actions] Right side of the header.
 */

/**
 * @param {CardProps} props
 * @returns {HTMLElement}
 */
export function Card({ title, body, actions }) {
  return h('section', { class: 'z-card' }, [
    h('header', { class: 'z-card__header' }, [h('h2', { text: title }), Spacer(), actions]),
    h('div', { class: 'z-card__body' }, body),
  ]);
}
