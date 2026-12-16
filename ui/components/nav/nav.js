import { h, hasState, setLocal, toggleState } from '../../lib/dom.js';
import { scrollHint } from '../../lib/scrollhint.js';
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
 * Where a strip of links starts so that `on` is fully in view and no label is cut at the start edge: the active link
 * is centred as far as it goes, then the start moves to the beginning of the nearest link that keeps it in view.
 * @param {readonly HTMLElement[]} links
 * @param {HTMLElement} on
 * @param {number} width The visible width of the strip.
 * @returns {number}
 */
export function stripStart(links, on, width) {
  const centred = on.offsetLeft - width / 2 + on.offsetWidth / 2;
  const fits = links.filter((l) => l.offsetLeft <= on.offsetLeft && l.offsetLeft + width >= on.offsetLeft + on.offsetWidth);
  return fits.reduce((best, l) => (Math.abs(l.offsetLeft - centred) < Math.abs(best - centred) ? l.offsetLeft : best), on.offsetLeft);
}

/**
 * Main navigation with a sliding indicator.
 * @param {NavProps} props
 */
export function Nav({ items, current }) {
  const indicator = h('span', { class: 'z-nav__indicator' });
  const badge = Badge(0);
  const links = items.map((item) => h('a', { class: 'z-nav__link', data: { id: item.id }, attrs: { href: item.href } }, [Icon({ name: item.icon }), item.label, item.key ? Kbd(item.key) : null, item.id === 'overview' ? badge : null]));
  const el = h('nav', { class: 'z-nav' }, [indicator, links]);
  scrollHint(el);
  function layout() {
    const on = links.find((l) => hasState(l, 'on'));
    if (!on) return;
    // On a narrow screen the nav is a strip: bring the current page into view without scrolling anything else.
    if (on.offsetLeft < el.scrollLeft || on.offsetLeft + on.offsetWidth > el.scrollLeft + el.clientWidth) el.scrollLeft = stripStart(links, on, el.clientWidth);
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
