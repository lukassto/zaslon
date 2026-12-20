import { h, hasState, toggleState } from '../../lib/dom.js';
import { scrollHint } from '../../lib/scrollhint.js';
import { Badge } from '../badge/index.js';
import { Icon } from '../icon/index.js';
import { Kbd } from '../kbd/index.js';
import { LiveDot } from '../livedot/index.js';

/**
 * @typedef {object} NavItem
 * @property {string} id
 * @property {string} label
 * @property {import('../icon/icon.js').IconProps['name']} icon
 * @property {string} href
 * @property {string} [key] Chord hint shown on hover, such as "g o".
 */

/**
 * @typedef {object} NavGroup
 * @property {string} id
 * @property {string} label
 * @property {readonly NavItem[]} items
 */

/**
 * @typedef {object} NavProps
 * @property {readonly NavGroup[]} groups The groups of the work areas, each under a quiet label.
 * @property {readonly NavItem[]} [bottom] Entries pinned to the foot of the sidebar, under the groups.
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
 * Main navigation: groups with a label, a pinned bottom pair, a count in the tail of the entries that have one and a
 * status dot on Health. The current entry is marked by a quiet fill and `aria-current`, never by colour.
 * @param {NavProps} props
 */
export function Nav({ groups, bottom = [], current }) {
  const badge = Badge(0);
  const learnCount = Badge(0, { tone: 'quiet' });
  const health = LiveDot({ variant: 'ok' });
  health.hidden = true;
  /** @param {NavItem} item */
  const link = (item) => {
    const tail = item.id === 'overview' ? badge : item.id === 'learn' ? learnCount : item.id === 'health' ? health : null;
    return h('a', { class: 'z-nav__link', data: { id: item.id }, attrs: { href: item.href, title: item.label } }, [Icon({ name: item.icon }), h('span', { class: 'z-nav__label', text: item.label }), item.key ? Kbd(item.key) : null, tail]);
  };
  const sections = groups.map((g) => ({ g, links: g.items.map(link) }));
  const pinned = bottom.map(link);
  const links = [...sections.flatMap((s) => s.links), ...pinned];
  const el = h('nav', { class: 'z-nav' }, [
    ...sections.map((s) => h('div', { class: 'z-nav__group' }, [h('div', { class: 'z-nav__heading', text: s.g.label }), ...s.links])),
    h('div', { class: 'z-nav__bottom' }, pinned),
  ]);
  scrollHint(el);
  function layout() {
    const on = links.find((l) => hasState(l, 'on'));
    if (!on) return;
    // On a narrow screen the nav is a strip: bring the current page into view without scrolling anything else.
    if (on.offsetLeft < el.scrollLeft || on.offsetLeft + on.offsetWidth > el.scrollLeft + el.clientWidth) el.scrollLeft = stripStart(links, on, el.clientWidth);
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
    /** @param {number} count The decisions that wait for a person; the one place the human colour shows. */
    setBadge(count) {
      badge.textContent = count ? String(count) : '';
      badge.hidden = !count;
    },
    /** @param {number} count Open suggestions on Learn. */
    setLearn(count) {
      learnCount.textContent = count ? String(count) : '';
      learnCount.hidden = !count;
    },
    /** @param {'ok' | 'warn' | 'fail'} tone The doctor result as a dot on Health. */
    setHealth(tone) {
      health.dataset.variant = tone;
      health.hidden = false;
    },
  };
}
