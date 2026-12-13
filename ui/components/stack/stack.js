import { h } from '../../lib/dom.js';

export const GAPS = Object.freeze({ xs: 1, sm: 1, snug: 1, md: 1, lg: 1, xl: 1 });
export const ALIGNS = Object.freeze({ center: 1, stretch: 1 });
/** `column` and `row` flow; `split`, `aside` and `duo` are page grids that fold into one column when the view is narrow. */
export const MEASURES = Object.freeze({ full: 1, reading: 1 });
export const DIRS = Object.freeze({ column: 1, row: 1, split: 1, aside: 1, duo: 1 });

/**
 * @typedef {object} StackProps
 * @property {import('../../lib/dom.js').Child} children
 * @property {keyof typeof GAPS} [gap]
 * @property {keyof typeof DIRS} [dir] `split`: two equal columns; `aside`: a fixed side column and the main one; `duo`: a list and a wider detail.
 * @property {keyof typeof ALIGNS} [align] Cross-axis alignment of a `row`: `center` (default) or `stretch`, for a field and a control of one height.
 * @property {keyof typeof MEASURES} [measure] `reading` keeps a calm column of about 680 px, centred.
 */

/**
 * The layout primitive of every page: a column, a wrapping row or a responsive grid.
 * @param {StackProps} props
 * @returns {HTMLDivElement}
 */
export function Stack({ children, gap = 'md', dir = 'column', measure = 'full', align = 'center' }) {
  return h('div', { class: 'z-stack', data: { gap, dir, measure, align } }, children);
}
