import { h, s } from '../../lib/dom.js';

export const SIZES = Object.freeze({ default: 1, lg: 1 });

/** The Stack mark, drawn on a 16 unit grid. Colour comes from CSS (`currentColor`). */
const MARK_BOX = 16;
const MARK_PARTS = Object.freeze([
  { opacity: 0.5, points: ['14,3 15,3 15,6 14,6 11,9 8,9 12,5 14,5', '3,5 6,5 5,6 3,6', '14,12 15,12 15,15 3,15 3,14 14,14'] },
  { opacity: 1, points: ['1,1 13,1 13,4 12,4 6,10 13,10 13,13 1,13 1,10 2,10 8,4 1,4'] },
]);

/** @returns {SVGElement} */
export function markSvg() {
  const svg = s('svg', { class: 'z-logo__mark', attrs: { viewBox: `0 0 ${MARK_BOX} ${MARK_BOX}`, 'aria-hidden': 'true' } });
  for (const part of MARK_PARTS) {
    const g = s('g', { attrs: { fill: 'currentColor', 'fill-opacity': part.opacity } });
    for (const points of part.points) g.appendChild(s('polygon', { attrs: { points } }));
    svg.appendChild(g);
  }
  return svg;
}

/**
 * @typedef {{ src?: string, size?: keyof typeof SIZES }} LogoProps `src` is a sanitised image URL of a custom theme; without it the mark is drawn. `lg` is the mark of a hero card.
 */

/**
 * @param {LogoProps} [props]
 * @returns {HTMLSpanElement}
 */
export function Logo({ src, size = 'default' } = {}) {
  const el = h('span', { class: 'z-logo', data: { size } });
  el.appendChild(src ? h('img', { class: 'z-logo__img', attrs: { src, alt: '' } }) : markSvg());
  return el;
}

/**
 * @param {string} text
 * @returns {HTMLSpanElement}
 */
export function LogoName(text) {
  return h('span', { class: 'z-logo__name', text });
}
