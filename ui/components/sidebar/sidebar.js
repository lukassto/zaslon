import { h } from '../../lib/dom.js';
import { Icon } from '../icon/index.js';
import { Kbd } from '../kbd/index.js';
import { LiveDot } from '../livedot/index.js';
import { Logo, LogoName } from '../logo/index.js';

/**
 * @typedef {object} SidebarProps
 * @property {string} appName
 * @property {string} [logoSrc]
 * @property {Node} nav
 * @property {string} searchLabel
 * @property {string} searchKey
 * @property {() => void} onSearch
 * @property {string} status Hook status line.
 * @property {string} product Product and version line.
 */

/**
 * @param {SidebarProps} props
 * @returns {HTMLElement}
 */
export function Sidebar({ appName, logoSrc, nav, searchLabel, searchKey, onSearch, status, product }) {
  return h('aside', { class: 'z-sidebar', attrs: { 'aria-label': 'Main' } }, [
    h('div', { class: 'z-sidebar__brand' }, [Logo({ src: logoSrc }), LogoName(appName)]),
    h('button', { class: 'z-sidebar__search', attrs: { type: 'button' }, on: { click: () => onSearch() } }, [Icon({ name: 'search' }), h('span', { text: searchLabel }), Kbd(searchKey)]),
    nav,
    h('div', { class: 'z-sidebar__foot' }, [h('div', { class: 'z-sidebar__version' }, [LiveDot(), status]), h('div', { text: product })]),
  ]);
}
