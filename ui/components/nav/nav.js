import { h, hasState, setLocal, toggleState } from '../../lib/dom.js';
import { Badge } from '../badge/index.js';
import { Icon } from '../icon/index.js';
import { Kbd } from '../kbd/index.js';

/**
 * @typedef {object} NavItem
 * @property {string} id
 * @property {string} label
 * @property {import('../icon/icon.js').IconProps['name']} icon
 * @property {string} href
 * @property {string} [key] Chord hint shown on hover, such as "g o".
 */

/**
 * @typedef {object} NavProps
 * @property {readonly NavItem[]} items
 * @property {string} current
 */

/**
 * Main navigation with a sliding indicator.
 * @param {NavProps} props
 */
export function Nav({ items, current }) {
  const indicator = h('span', { class: 'z-nav__indicator' });
  const badge = Badge(0);
  const links = items.map((item) => h('a', { class: 'z-nav__link', data: { id: item.id }, attrs: { href: item.href } }, [Icon({ name: item.icon }), item.label, item.key ? Kbd(item.key) : null, item.id === 'overview' ? badge : null]));
  const el = h('nav', { class: 'z-nav' }, [indicator, links]);
  function layout() {
    const on = links.find((l) => hasState(l, 'on'));
    if (!on) return;
    setLocal(indicator, 'y', `${on.offsetTop}px`);
    setLocal(indicator, 'h', `${on.offsetHeight}px`);
    toggleState(indicator, 'ready', true);
  }
  /** @param {string} id */
  function setCurrent(id) {
    for (const l of links) {
      const on = l.dataset.id === id;
      toggleState(l, 'on', on);
      if (on) l.setAttribute('aria-current', 'page');
      else l.removeAttribute('aria-current');
    }
    layout();
  }
  setCurrent(current);
  return {
    el,
    setCurrent,
    layout,
    /** @param {number} count */
    setBadge(count) {
      badge.textContent = count ? String(count) : '';
      badge.hidden = !count;
    },
  };
}
