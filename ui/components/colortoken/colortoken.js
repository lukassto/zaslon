import { t } from '../../lib/i18n.js';
import { h } from '../../lib/dom.js';

const HEX = /^#[0-9a-fA-F]{6}([0-9a-fA-F]{2})?$/;

/**
 * @typedef {object} ColortokenProps
 * @property {string} label
 * @property {string} value Hex colour, with an optional alpha pair.
 * @property {(hex: string) => void} onChange Called with a valid colour only.
 */

/**
 * One colour token: a colour input and the hex text, kept together.
 * @param {ColortokenProps} props
 */
export function Colortoken({ label, value, onChange }) {
  const swatch = h('input', { class: 'z-colortoken__swatch', attrs: { type: 'color', 'aria-label': label } });
  const hex = h('input', { class: 'z-colortoken__hex', attrs: { type: 'text', maxlength: 9, 'aria-label': t('colortoken.hex_label', { label }), spellcheck: 'false' } });
  swatch.addEventListener('input', () => onChange(swatch.value));
  hex.addEventListener('change', () => {
    if (HEX.test(hex.value)) onChange(hex.value);
    else hex.value = swatch.value;
  });
  /** @param {string} next */
  const set = (next) => {
    swatch.value = next.slice(0, 7).toLowerCase();
    if (document.activeElement !== hex) hex.value = next;
  };
  set(value);
  return { el: h('label', { class: 'z-colortoken' }, [swatch, h('span', { class: 'z-colortoken__label', text: label }), hex]), set };
}
