import { h } from '../../lib/dom.js';

export const GAPS = Object.freeze({ none: 1, xs: 1, sm: 1, snug: 1, md: 1, lg: 1, xl: 1 });
export const ALIGNS = Object.freeze({ center: 1, start: 1, stretch: 1, middle: 1 });
export const JUSTIFY = Object.freeze({ start: 1, between: 1 });
/** `column` and `row` flow; `split`, `aside`, `duo`, `tiles` and `cols` are page grids that fold into one column when the view is narrow. */
export const MEASURES = Object.freeze({ full: 1, reading: 1 });
export const DIRS = Object.freeze({ column: 1, row: 1, split: 1, aside: 1, duo: 1, tiles: 1, cols: 1 });

/**
 * @typedef {object} StackProps
 * @property {import('../../lib/dom.js').Child} children
 * @property {keyof typeof GAPS} [gap]
 * @property {keyof typeof DIRS} [dir] `split`: two equal columns; `aside`: a fixed side column and the main one; `duo`: a list and a wider detail; `tiles`: auto-fit cards; `cols`: auto-fit wide columns. `tiles` and `cols` keep their own rhythm unless a gap other than `md` is set.
 * @property {keyof typeof ALIGNS} [align] Cross-axis alignment of a `row`: `center` (default), `start` or `stretch`, for a field and a control of one height. A column with `middle` centres its children and their text, as the About page does.
 * @property {keyof typeof JUSTIFY} [justify] Main-axis spread of a `row`: `start` (default) or `between`, for a text and its action.
 * @property {keyof typeof MEASURES} [measure] `reading` keeps a calm column of about 680 px, centred.
 */

/**
 * The layout primitive of every page: a column, a wrapping row or a responsive grid. The only one; pages never lay out with their own styles.
 * @param {StackProps} props
 * @returns {HTMLDivElement}
 */
export function Stack({ children, gap = 'md', dir = 'column', measure = 'full', align = 'center', justify = 'start' }) {
  return h('div', { class: 'z-stack', data: { gap, dir, measure, align, justify } }, children);
}
