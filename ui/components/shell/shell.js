import { h } from '../../lib/dom.js';
import { IconButton } from '../iconbutton/index.js';
import { Spacer } from '../spacer/index.js';

export const DOCKS = Object.freeze({ split: 1, drawer: 1 });

/**
 * @typedef {object} ShellProps
 * @property {Node} sidebar
 * @property {string} title
 * @property {string} hint
 * @property {readonly Node[]} [topActions] Right side of the top bar.
 * @property {Node} [console] The console pane, docked in the body.
 * @property {Node} [drawer] The explain drawer, overlaying the shell.
 * @property {string} [menuLabel] Accessible name of the narrow-screen menu button.
 */

/**
 * The application frame: sidebar, top bar, view and the console dock. The shell is a size container, so the
 * sidebar and the console adapt to the space they get, not to the screen.
 * @param {ShellProps} props
 */
export function Shell({ sidebar, title, hint, topActions = [], console: consolePane, drawer, menuLabel = 'Menu' }) {
  const heading = h('h1', { text: title });
  const sub = h('p', { text: hint });
  const view = h('main', { class: 'z-shell__view', attrs: { tabindex: '-1' } });
  const el = h('div', { class: 'z-shell', data: { console: 'closed', dock: 'split', menu: 'closed' } }, [
    sidebar,
    h('div', { class: 'z-shell__main' }, [
      h('header', { class: 'z-shell__top' }, [
        IconButton({ label: menuLabel, icon: 'activity', onClick: () => api.setMenu(el.dataset.menu !== 'open') }),
        h('div', { class: 'z-shell__title' }, [heading, sub]),
        Spacer(),
        topActions,
      ]),
      h('div', { class: 'z-shell__body' }, [view, consolePane]),
    ]),
    drawer,
  ]);
  sidebar.addEventListener('click', (e) => {
    if (e.target instanceof Element && e.target.closest('a')) api.setMenu(false);
  });
  const api = {
    el,
    view,
    /**
     * @param {string} nextTitle
     * @param {string} nextHint
     */
    setTitle(nextTitle, nextHint) {
      heading.textContent = nextTitle;
      sub.textContent = nextHint;
    },
    /**
     * @param {boolean} open
     * @param {keyof typeof DOCKS} dock
     */
    setConsole(open, dock) {
      el.dataset.console = open ? 'open' : 'closed';
      el.dataset.dock = dock;
    },
    /** @param {boolean} open Narrow screens only: shows the sidebar as a panel. */
    setMenu(open) {
      el.dataset.menu = open ? 'open' : 'closed';
    },
  };
  return api;
}
