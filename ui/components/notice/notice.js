import { h } from '../../lib/dom.js';

export const TONES = Object.freeze({ info: 1, ok: 1, warn: 1, bad: 1 });

/**
 * @typedef {object} NoticeProps
 * @property {keyof typeof TONES} [tone]
 * @property {string} [title] Bold lead-in.
 * @property {Node | string} [body]
 */

/**
 * A short message in the page flow, for validation results, warnings and the "drafts only" notice.
 * @param {NoticeProps} props
 * @returns {HTMLDivElement}
 */
export function Notice({ tone = 'info', title, body }) {
  return h('div', { class: 'z-notice', data: { tone }, attrs: { role: tone === 'bad' ? 'alert' : 'status' } }, [title ? h('b', { text: title }) : null, title && body ? ' ' : null, body]);
}
