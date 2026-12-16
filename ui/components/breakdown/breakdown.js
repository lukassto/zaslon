import { t } from '../../lib/i18n.js';
import { formatCount, formatShare } from '../../lib/format.js';
import { h, setLocal, toggleState } from '../../lib/dom.js';

/** Colour slots of the bar, in order; everything after the top rows is "Other" (slot `o`). */
export const SLOTS = Object.freeze(['0', '1', '2', '3']);
export const OTHER = 'o';
export const DEFAULT_TOP = 4;

/**
 * Splits rows into the top rows and the rest. The rest is only folded when it has at least two rows. A row the server
 * already summed up as "other" (`other: true`) never ranks: it ends the list, or joins the folded rest.
 * @template {{ count: number, other?: boolean }} T
 * @param {readonly T[]} rows
 * @param {number} topN
 * @returns {{ top: T[], rest: T[], total: number }}
 */
export function splitRows(rows, topN) {
  const live = rows.filter((r) => r.count > 0);
  const named = live.filter((r) => !r.other).sort((a, b) => b.count - a.count);
  const summed = live.filter((r) => r.other);
  const total = live.reduce((sum, r) => sum + r.count, 0) || 1;
  const fold = named.length + summed.length > topN + 1;
  const shown = fold ? named.slice(0, topN) : named;
  const rest = fold ? [...named.slice(topN), ...summed] : [];
  return { top: fold ? shown : [...shown, ...summed], rest, total };
}

/**
 * @typedef {object} BreakdownProps
 * @property {string} title
 * @property {readonly { key: string, label: string, count: number, other?: boolean }[]} rows
 * @property {number} [topN]
 * @property {string} [unit]
 * @property {(key: string) => void} [onSelect] Opens the matching filter in Activity.
 */

/**
 * Share breakdown: one stacked bar, the top rows and one expandable "Other" row.
 * @param {BreakdownProps} props
 * @returns {HTMLDivElement}
 */
export function Breakdown({ title, rows, topN = DEFAULT_TOP, unit = '', onSelect }) {
  const { top, rest, total } = splitRows(rows, topN);
  const restSum = rest.reduce((sum, r) => sum + r.count, 0);
  /**
   * @param {{ key: string, label: string, count: number }} r
   * @param {string} slot
   * @param {boolean} [sub]
   */
  const row = (r, slot, sub = false) => h('button', { class: 'z-breakdown__row', data: { state: sub ? 'sub' : undefined }, attrs: { type: 'button', title: t('breakdown.open_in_activity', { label: r.label }) }, on: { click: () => onSelect?.(r.key) } }, [
    h('i', { class: 'z-breakdown__swatch', data: { slot } }),
    h('span', { class: 'z-breakdown__label', text: r.label }),
    h('span', { class: 'z-breakdown__percent', data: { num: true }, text: formatShare(r.count, total) }),
    h('span', { class: 'z-breakdown__count', data: { num: true }, text: formatCount(r.count) }),
  ]);
  /**
   * @param {number} count
   * @param {string} slot
   * @param {string} label
   */
  const segment = (count, slot, label) => {
    const i = h('i', { data: { slot }, attrs: { title: `${label} ${formatShare(count, total)}` } });
    setLocal(i, 'grow', count);
    return i;
  };
  const bar = h('div', { class: 'z-breakdown__bar', attrs: { role: 'img', 'aria-label': t('breakdown.proportions', { title }) } }, [
    top.map((r, i) => segment(r.count, r.other ? OTHER : SLOTS[i % SLOTS.length], r.label)),
    rest.length ? segment(restSum, OTHER, t('breakdown.other')) : null,
  ]);
  const list = h('div', { class: 'z-breakdown__list' }, top.map((r, i) => row(r, r.other ? OTHER : SLOTS[i % SLOTS.length])));
  if (rest.length) {
    const inner = h('div', { class: 'z-breakdown__restin' }, rest.map((r) => row(r, OTHER, true)));
    const wrap = h('div', { class: 'z-breakdown__rest' }, h('div', { class: 'z-section__collapse' }, h('div', { class: 'z-section__collapsein' }, inner)));
    const other = h('button', { class: 'z-breakdown__row z-breakdown__other', attrs: { type: 'button', 'aria-expanded': 'false' } }, [
      h('i', { class: 'z-breakdown__swatch', data: { slot: OTHER } }),
      h('span', { class: 'z-breakdown__label' }, [h('span', { class: 'z-section__chevron', attrs: { 'aria-hidden': 'true' } }), t('breakdown.other_count', { count: rest.length })]),
      h('span', { class: 'z-breakdown__percent', data: { num: true }, text: formatShare(restSum, total) }),
      h('span', { class: 'z-breakdown__count', data: { num: true }, text: formatCount(restSum) }),
    ]);
    other.addEventListener('click', () => {
      const open = other.getAttribute('aria-expanded') !== 'true';
      other.setAttribute('aria-expanded', String(open));
      toggleState(wrap, 'open', open);
    });
    list.append(other, wrap);
  }
  return h('div', { class: 'z-breakdown' }, [
    h('div', { class: 'z-breakdown__head' }, [h('span', { class: 'z-breakdown__title', text: title }), h('span', { class: 'z-breakdown__total', data: { num: true }, text: formatCount(total) + (unit ? ` ${unit}` : '') })]),
    bar,
    list,
  ]);
}
