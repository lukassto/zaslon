import { h, setLocal } from '../../lib/dom.js';

/** Row widths in percent, the design's staircase. */
export const WIDTHS = Object.freeze([92, 83, 74, 65, 56, 47]);

/**
 * @param {{ rows?: number }} [props]
 * @returns {HTMLDivElement}
 */
export function Skeleton({ rows = WIDTHS.length } = {}) {
  const wrap = h('div', { class: 'z-skeleton__wrap', attrs: { 'aria-hidden': 'true' } });
  for (let i = 0; i < rows; i++) {
    const row = h('div', { class: 'z-skeleton' });
    setLocal(row, 'w', `${WIDTHS[i % WIDTHS.length]}%`);
    wrap.appendChild(row);
  }
  return wrap;
}
