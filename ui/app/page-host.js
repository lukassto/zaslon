/** Mounts the page of a route: loads its module, shows a skeleton when that takes long, and turns a failure into a notice. */
import { clock } from '../lib/clock.js';
import { t } from '../lib/i18n.js';
import { motionFull } from '../lib/motion.js';
import { ui } from '../index.js';
import { createRouter, formatHash } from './router.js';

const SKELETON_DELAY_MS = 150;

/** @param {string} text @returns {import('./context.js').PageInstance} */
const notice = (text) => ({ el: ui.Empty({ text }) });

/**
 * @param {object} o
 * @param {readonly import('./context.js').PageDef[]} o.pages
 * @param {ReturnType<typeof ui.Shell>} o.shell
 * @param {(page: import('./context.js').PageDef | null) => void} o.onPage Told which page is open, or none for an address that matches no page, so the nav and the key hints follow.
 * @param {import('./router.js').RouterOptions['redirect']} [o.redirect]
 * @param {import('./services.js').Services} o.services
 * @param {{ close: () => void, open: (e: import('../api/types.js').Entry) => void, showInConsole: (e: import('../api/types.js').Entry) => void, isConsoleOpen: () => boolean, setSubject: (e: import('../api/types.js').Entry) => void }} o.panels
 */
export function createPageHost({ pages, shell, onPage, services, panels, redirect }) {
  /** @type {import('./context.js').AppContext['openEntry']} */
  const openEntry = (e) => (panels.isConsoleOpen() ? panels.setSubject(e) : panels.open(e));
  return createRouter({
    pages,
    redirect,
    onNavigate: (next, _params, unknown) => {
      shell.setTitle(unknown === null ? next.title : t('app.route_unknown.title'), unknown === null ? next.hint : '');
      onPage(unknown === null ? next : null);
      panels.close();
    },
    place: (node) => {
      shell.place(node);
      shell.view.scrollTop = 0;
      if (node instanceof Element) node.setAttribute('data-enter', 'page');
    },
    transition: (run) => (motionFull() && typeof document.startViewTransition === 'function' ? void document.startViewTransition(run) : run()),
    async mount({ page, params, unknown }) {
      if (unknown !== null) return { el: ui.Empty({ text: t('app.route_unknown.text'), action: ui.Link({ label: t('app.route_unknown.back'), href: formatHash(pages[0].id) }) }) };
      const wait = clock().setTimeout(() => shell.place(ui.Skeleton()), SKELETON_DELAY_MS);
      try {
        if (!page.load) return notice(t('app.page_not_built'));
        const mod = await page.load();
        return await mod.render({ ...services, ...services.env, params, openEntry, showInConsole: panels.showInConsole, setHeader: (header) => (header ? shell.setHeader(header) : shell.setTitle(page.title, page.hint)), onWrite: () => void services.needs.refresh() });
      } catch (e) {
        return notice(e instanceof Error && e.message ? e.message : t('app.page_load_failed'));
      } finally {
        clock().clearTimeout(wait);
      }
    },
  });
}
