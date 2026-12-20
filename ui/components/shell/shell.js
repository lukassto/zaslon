import { h } from '../../lib/dom.js';
import { PageHeader } from '../pageheader/index.js';

export const DOCKS = Object.freeze({ split: 1, drawer: 1 });

/**
 * @typedef {object} ShellProps
 * @property {Node} sidebar
 * @property {string} title
 * @property {string} hint
 * @property {Node} statusbar The thin footer under sidebar and view.
 * @property {Node} [banner] A strip over the bottom edge of the view, shown while changes are on.
 * @property {Node} [console] The console pane, docked in the body.
 * @property {Node} [drawer] The explain drawer, overlaying the shell.
 */

/**
 * The application frame: sidebar, view with the page header on top, the console dock and the status bar. The shell is
 * a size container, so the sidebar and the console adapt to the space they get, not to the screen. On a narrow screen
 * the sidebar is a bar of tabs above the view.
 * @param {ShellProps} props
 */
export function Shell({ sidebar, title, hint, statusbar, banner, console: consolePane, drawer }) {
  const head = h('div', { class: 'z-shell__head' }, PageHeader({ title, sub: hint }));
  const content = h('div', { class: 'z-shell__content' });
  const view = h('main', { class: 'z-shell__view', attrs: { tabindex: '-1' } }, h('div', { class: 'z-shell__page' }, [head, content]));
  const el = h('div', { class: 'z-shell', data: { console: 'closed', dock: 'split' } }, [
    sidebar,
    h('div', { class: 'z-shell__main' }, [h('div', { class: 'z-shell__body' }, [view, consolePane, banner])]),
    statusbar,
    drawer,
  ]);
  const api = {
    el,
    view,
    /**
     * The header of the current page. A page that has actions of its own passes them here; the shell keeps the place.
     * @param {import('../pageheader/pageheader.js').PageHeaderProps} props
     */
    setHeader(props) {
      head.replaceChildren(PageHeader(props));
    },
    /**
     * @param {string} nextTitle
     * @param {string} nextHint
     */
    setTitle(nextTitle, nextHint) {
      api.setHeader({ title: nextTitle, sub: nextHint });
    },
    /** @param {Node | null} node The page under the header; null clears it. */
    place(node) {
      content.replaceChildren(...(node ? [node] : []));
    },
    /**
     * @param {boolean} open
     * @param {keyof typeof DOCKS} dock
     */
    setConsole(open, dock) {
      el.dataset.console = open ? 'open' : 'closed';
      el.dataset.dock = dock;
    },
  };
  return api;
}
