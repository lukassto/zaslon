import { t } from '../../lib/i18n.js';
import { h, setLocal, toggleState } from '../../lib/dom.js';

/**
 * @typedef {object} SwatchrowProps
 * @property {readonly string[]} colors Hex colours offered.
 * @property {string} value Current colour.
 * @property {string} customLabel Label of the free colour input.
 * @property {(hex: string) => void} onPick
 */

/**
 * Round colour choices plus one free colour input.
 * @param {SwatchrowProps} props
 */
export function Swatchrow({ colors, value, customLabel, onPick }) {
  const buttons = colors.map((hex) => {
    const b = h('button', { class: 'z-swatchrow__swatch', attrs: { type: 'button', title: hex, 'aria-label': t('swatchrow.accent', { hex }) }, on: { click: () => onPick(hex) } });
    setLocal(b, 'c', hex);
    return { hex, b };
  });
  const custom = h('input', { class: 'z-swatchrow__custom', attrs: { type: 'color', 'aria-label': customLabel } });
  custom.addEventListener('input', () => onPick(custom.value));
  const el = h('div', { class: 'z-swatchrow' }, [buttons.map((x) => x.b), h('label', { class: 'z-swatchrow__label', attrs: { title: t('swatchrow.custom') } }, [custom, h('span', { text: t('swatchrow.custom') })])]);
  /** @param {string} next */
  const set = (next) => {
    for (const { hex, b } of buttons) toggleState(b, 'on', hex.toLowerCase() === next.slice(0, 7).toLowerCase());
    custom.value = next.slice(0, 7).toLowerCase();
  };
  set(value);
  return { el, set };
}
