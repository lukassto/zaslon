import { h, s } from '../../lib/dom.js';

const W = 480;
const H = 120;
const PAD = 6;

/**
 * @typedef {object} ChartProps
 * @property {string} title
 * @property {readonly { name: string, values: readonly number[] }[]} series One to two lines; the first is the accent line.
 * @property {readonly string[]} [labels] Captions under the plot, evenly spread.
 * @property {number} [max] Top of the value axis; defaults to the largest value.
 * @property {number} [budget] A dashed reference line at this value.
 * @property {string} [summary] Right aligned figure in the header.
 */

/**
 * @param {readonly number[]} values
 * @param {number} max
 * @returns {string} SVG polyline points.
 */
export function points(values, max) {
  const step = values.length > 1 ? W / (values.length - 1) : 0;
  return values.map((v, i) => `${(i * step).toFixed(1)},${(H - PAD - (Math.min(v, max) / max) * (H - 2 * PAD)).toFixed(1)}`).join(' ');
}

/**
 * A small line chart, drawn from plain numbers.
 * @param {ChartProps} props
 * @returns {HTMLDivElement}
 */
export function Chart({ title, series, labels = [], max, budget, summary }) {
  const top = max ?? Math.max(1, ...series.flatMap((x) => x.values));
  const y = budget === undefined ? 0 : H - PAD - (Math.min(budget, top) / top) * (H - 2 * PAD);
  const svg = s('svg', { class: 'z-chart__plot', attrs: { viewBox: `0 0 ${W} ${H}`, preserveAspectRatio: 'none', role: 'img', 'aria-label': title } }, [
    budget === undefined ? null : s('line', { class: 'z-chart__budget', attrs: { x1: 0, x2: W, y1: y, y2: y } }),
    ...series.map((x, i) => s('polyline', { class: 'z-chart__line', data: { slot: String(i) }, attrs: { points: points(x.values, top), fill: 'none', 'vector-effect': 'non-scaling-stroke' } })),
  ]);
  return h('div', { class: 'z-chart' }, [
    h('div', { class: 'z-chart__head' }, [h('span', { class: 'z-chart__title', text: title }), summary ? h('span', { class: 'z-chart__summary', data: { num: true }, text: summary }) : null]),
    svg,
    h('div', { class: 'z-chart__labels' }, labels.map((l) => h('span', { text: l }))),
  ]);
}
