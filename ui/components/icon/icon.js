import { s } from '../../lib/dom.js';
import { ICON_PATHS } from './paths.js';

/** Icon grid and stroke come from the design: a 16 unit box, 1.4 stroke, round caps. */
const BOX = 16;
const STROKE = 1.4;

export const NAMES = Object.freeze(Object.keys(ICON_PATHS));

/**
 * @typedef {{ name: import('./paths.js').IconName }} IconProps
 */

/**
 * @param {IconProps} props
 * @returns {SVGElement}
 */
export function Icon({ name }) {
  const el = s('svg', {
    class: 'z-icon',
    attrs: { viewBox: `0 0 ${BOX} ${BOX}`, width: BOX, height: BOX, fill: 'none', stroke: 'currentColor', 'stroke-width': STROKE, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' },
  });
  for (const [tag, attrs] of ICON_PATHS[name] ?? []) el.appendChild(s(tag, { attrs }));
  return el;
}
