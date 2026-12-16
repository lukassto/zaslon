import { h, s } from '../../lib/dom.js';

export const TONES = Object.freeze({ neutral: 1, allow: 1, ask: 1, deny: 1 });

/** Sparkline box of the design. */
const SPARK_W = 70;
const SPARK_H = 22;
const SPARK_PAD = 2;

/**
 * @param {readonly number[]} values
 * @returns {string} SVG polyline points.
 */
export function sparkPoints(values) {
  const max = Math.max(...values, 1);
  const step = values.length > 1 ? SPARK_W / (values.length - 1) : 0;
  return values.map((v, i) => `${(i * step).toFixed(1)},${(SPARK_H - SPARK_PAD - (v / max) * (SPARK_H - 2 * SPARK_PAD)).toFixed(1)}`).join(' ');
}

/**
 * @typedef {object} TileProps
 * @property {string} label
 * @property {string} value
 * @property {string} [sub]
 * @property {keyof typeof TONES} [tone]
 * @property {readonly number[]} [spark] Last values, drawn as a line.
 * @property {Node} [ring] A countdown ring below the value.
 */

/**
 * @param {TileProps} props
 * @returns {HTMLDivElement}
 */
export function Tile({ label, value, sub, tone = 'neutral', spark, ring }) {
  const sparkEl = spark?.length
    ? s('svg', { class: 'z-tile__spark', attrs: { viewBox: `0 0 ${SPARK_W} ${SPARK_H}`, 'aria-hidden': 'true' } }, s('polyline', { attrs: { points: sparkPoints(spark), fill: 'none', stroke: 'currentColor', 'stroke-width': 1.6, 'stroke-linejoin': 'round' } }))
    : null;
  return h('div', { class: 'z-tile', data: { tone } }, [
    sparkEl,
    h('div', { class: 'z-tile__label', text: label }),
    h('div', { class: 'z-tile__value', data: { num: true }, text: value }),
    sub ? h('div', { class: 'z-tile__sub', text: sub }) : null,
    ring ? h('div', { class: 'z-tile__ring' }, ring) : null,
  ]);
}
