import { h, toggleState } from '../../lib/dom.js';
import { roveIndex } from '../../lib/keys.js';

/**
 * @typedef {object} SegmentedProps
 * @property {readonly { value: string, label: string }[]} items
 * @property {string} value
 * @property {(value: string) => void} [onChange]
 */

/**
 * Single choice. Arrow keys move the choice, Home and End jump.
 * @param {SegmentedProps} props
 * @returns {{ el: HTMLDivElement, set: (value: string) => void, value: () => string }}
 */
export function Segmented({ items, value, onChange }) {
  let current = value;
  const buttons = items.map((item) => h('button', { class: 'z-segmented__item', data: { value: item.value }, attrs: { type: 'button' }, text: item.label }));
  const el = h('div', { class: 'z-segmented', attrs: { role: 'group' } }, buttons);
  const paint = () => {
    for (const b of buttons) {
      const on = b.dataset.value === current;
      toggleState(b, 'on', on);
      b.setAttribute('aria-pressed', String(on));
      b.tabIndex = on ? 0 : -1;
    }
  };
  /** @param {string} next */
  const choose = (next) => {
    if (next === current) return;
    current = next;
    paint();
    onChange?.(next);
  };
  buttons.forEach((b, i) => {
    b.addEventListener('click', () => choose(items[i].value));
    b.addEventListener('keydown', (e) => {
      const key = /** @type {KeyboardEvent} */ (e).key;
      const next = roveIndex(key, i, items.length);
      if (next === null) return;
      e.preventDefault();
      choose(items[next].value);
      buttons[next].focus();
    });
  });
  paint();
  return { el, set: choose, value: () => current };
}
