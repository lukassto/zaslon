import { h } from '../../lib/dom.js';
import { t } from '../../lib/i18n.js';

export const VERDICTS = Object.freeze({ allow: 1, ask: 1, deny: 1 });
export const OUTCOMES = Object.freeze({ ran: 1, stopped: 1 });

/**
 * @typedef {object} ChipProps
 * @property {keyof typeof VERDICTS} verdict The code stays the verdict everywhere (filters, URLs, export); the label shown for it comes from the catalogue and is never themeable.
 * @property {keyof typeof OUTCOMES} [outcome] Shown as "ask (ran)" for an answered ask.
 * @property {boolean} [monitored] Monitor mode: the verdict was only recorded.
 * @property {boolean} [pip] A dot and the word, no box: for long lists, where a filled box on every row would make the page loud. Only ask and deny take a colour.
 */

/**
 * @param {ChipProps} props
 * @returns {HTMLSpanElement}
 */
export function Chip({ verdict, outcome, monitored = false, pip = false }) {
  return h('span', { class: 'z-chip', data: { verdict, outcome, state: [monitored ? 'monitored' : '', pip ? 'pip' : ''].filter(Boolean).join(' ') || undefined }, text: t(`chip.verdict.${verdict}`) });
}
