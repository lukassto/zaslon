import { h } from '../../lib/dom.js';
import { t } from '../../lib/i18n.js';

export const STATUSES = Object.freeze({ pass: 1, warn: 1, fail: 1 });

/**
 * @typedef {object} CheckrowProps
 * @property {keyof typeof STATUSES} status
 * @property {string} title
 * @property {string} detail
 * @property {readonly Node[]} [actions] A fix is a command to copy or a safe local action.
 */

/**
 * One result of the doctor report: a pip and the word of its state, then the message, the check id and the fix.
 * Rows touch and a hairline separates them, so a long report reads as one list.
 * @param {CheckrowProps} props
 * @returns {HTMLDivElement}
 */
export function Checkrow({ status, title, detail, actions = [] }) {
  return h('div', { class: 'z-checkrow', data: { status } }, [
    h('span', { class: 'z-checkrow__status', text: t(`checkrow.status.${status}`) }),
    h('div', { class: 'z-checkrow__body' }, [h('b', { text: title }), h('div', { class: 'z-checkrow__detail', text: detail }), actions.length ? h('div', { class: 'z-checkrow__actions' }, actions) : null]),
  ]);
}
