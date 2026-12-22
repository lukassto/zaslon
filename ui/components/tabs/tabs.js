import { h, setLocal, toggleState } from '../../lib/dom.js';
import { Badge } from '../badge/index.js';
import { digitIndex, roveIndex } from '../../lib/keys.js';
import { scrollHint } from '../../lib/scrollhint.js';

export const DIRS = Object.freeze({ row: 1, column: 1 });

/** A column moves with the vertical arrows; `roveIndex` knows the horizontal ones. */
const ARROWS = /** @type {Record<string, string>} */ ({ ArrowDown: 'ArrowRight', ArrowUp: 'ArrowLeft' });

/**
 * @typedef {object} TabsProps
 * @property {readonly { id: string, label: string, badge?: number }[]} items A positive `badge` shows the count of decisions that wait after the label, in the one colour that is for them.
 * @property {string} value
 * @property {(id: string) => void} [onChange]
 * @property {'row' | 'column'} [dir] `column` is a vertical list of sub-pages, with the arrow keys up and down.
 */

/**
 * Tab list with a sliding indicator. Arrow keys and Home/End move, digits jump to a tab.
 * @param {TabsProps} props
 * @returns {{ el: HTMLDivElement, set: (id: string) => void, value: () => string, layout: () => void }}
 */
export function Tabs({ items, value, onChange, dir = 'row' }) {
  let current = value;
  const indicator = h('span', { class: 'z-tabs__indicator' });
  const tabs = items.map((item) => h('button', { class: 'z-tabs__tab', data: { id: item.id }, attrs: { type: 'button', role: 'tab' } }, [item.label, item.badge ? Badge(item.badge) : null]));
  const el = h('div', { class: 'z-tabs', data: { dir }, attrs: { role: 'tablist', 'aria-orientation': dir === 'column' ? 'vertical' : 'horizontal' } }, [dir === 'row' ? indicator : null, tabs]);
  scrollHint(el);

  function layout() {
    const on = tabs.find((t) => t.dataset.id === current);
    if (!on) return;
    setLocal(indicator, 'x', `${on.offsetLeft}px`);
    setLocal(indicator, 'w', `${on.offsetWidth}px`);
  }
  function paint() {
    for (const t of tabs) {
      const on = t.dataset.id === current;
      toggleState(t, 'on', on);
      t.setAttribute('aria-selected', String(on));
      t.tabIndex = on ? 0 : -1;
    }
    layout();
  }
  /** @param {string} id */
  function set(id) {
    if (id === current) return;
    current = id;
    paint();
    onChange?.(id);
  }
  tabs.forEach((t, i) => {
    t.addEventListener('click', () => set(items[i].id));
    t.addEventListener('keydown', (e) => {
      const key = /** @type {KeyboardEvent} */ (e).key;
      const next = roveIndex(dir === 'column' ? ARROWS[key] ?? key : key, i, items.length) ?? digitIndex(key, items.length);
      if (next === null) return;
      e.preventDefault();
      set(items[next].id);
      tabs[next].focus();
    });
  });
  paint();
  // The first layout runs before the tabs are in the page and measures zero; measure again once they have a size.
  if (typeof ResizeObserver === 'function') new ResizeObserver(layout).observe(el);
  return { el, set, value: () => current, layout };
}
