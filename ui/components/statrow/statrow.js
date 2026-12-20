import { h } from '../../lib/dom.js';

/**
 * @typedef {object} StatProps
 * @property {string} value The number, already formatted.
 * @property {string} [unit] Shown small after the number, for example `ms`.
 * @property {string} label What the number counts.
 * @property {string} [cap] One quiet line under the label, for the number's context.
 * @property {string} [title] Tooltip that explains a term of the guard.
 */

/**
 * A row of at most four numbers with no cards around them: hairlines above and below and between. The number is the
 * largest thing in the row, so the eye reads size before colour.
 * @param {{ items: readonly StatProps[] }} props
 * @returns {HTMLElement}
 */
export function StatRow({ items }) {
  return h('div', { class: 'z-statrow', data: { num: true } }, items.slice(0, 4).map(({ value, unit, label, cap, title }) => h('div', { class: 'z-statrow__stat', attrs: { title } }, [
    h('div', { class: 'z-statrow__value' }, [value, unit ? h('small', { class: 'z-statrow__unit', text: unit }) : null]),
    h('div', { class: 'z-statrow__label', text: label }),
    cap ? h('div', { class: 'z-statrow__cap', text: cap }) : null,
  ])));
}
