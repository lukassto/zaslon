import { h } from '../../lib/dom.js';

export const STATUSES = Object.freeze({ pass: 1, warn: 1, fail: 1 });

/**
 * @typedef {object} CheckrowProps
 * @property {keyof typeof STATUSES} status
 * @property {string} title
 * @property {string} detail
 * @property {Node} [action] A command to copy or a link.
 */

/**
 * One line of the doctor report.
 * @param {CheckrowProps} props
 * @returns {HTMLDivElement}
 */
export function Checkrow({ status, title, detail, action }) {
  return h('div', { class: 'z-checkrow', data: { status } }, [
    h('span', { class: 'z-checkrow__status', text: status }),
    h('div', {}, [h('b', { text: title }), h('div', { class: 'z-checkrow__detail', text: detail }), action]),
  ]);
}
