import { h, setLocal, toggleState } from '../../lib/dom.js';
import { digitIndex, roveIndex } from '../../lib/keys.js';
import { scrollHint } from '../../lib/scrollhint.js';

/**
 * @typedef {object} TabsProps
 * @property {readonly { id: string, label: string, badge?: number }[]} items A positive `badge` shows a count after the label.
 * @property {string} value
 * @property {(id: string) => void} [onChange]
 */

/**
 * Tab list with a sliding indicator. Arrow keys and Home/End move, digits jump to a tab.
 * @param {TabsProps} props
 * @returns {{ el: HTMLDivElement, set: (id: string) => void, value: () => string, layout: () => void }}
 */
export function Tabs({ items, value, onChange }) {
  let current = value;
  const indicator = h('span', { class: 'z-tabs__indicator' });
  const tabs = items.map((item) => h('button', { class: 'z-tabs__tab', data: { id: item.id }, attrs: { type: 'button', role: 'tab' } }, [item.label, item.badge ? h('b', { class: 'z-tabs__badge', text: String(item.badge) }) : null]));
  const el = h('div', { class: 'z-tabs', attrs: { role: 'tablist' } }, [indicator, tabs]);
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
      const next = roveIndex(key, i, items.length) ?? digitIndex(key, items.length);
      if (next === null) return;
      e.preventDefault();
      set(items[next].id);
      tabs[next].focus();
    });
  });
  paint();
  return { el, set, value: () => current, layout };
}
