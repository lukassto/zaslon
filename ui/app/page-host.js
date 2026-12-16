/** Mounts the page of a route: loads its module, shows a skeleton when that takes long, and turns a failure into a notice. */
import { clock } from '../lib/clock.js';
import { t } from '../lib/i18n.js';
import { motionFull } from '../lib/motion.js';
import { ui } from '../index.js';
import { createRouter } from './router.js';

const SKELETON_DELAY_MS = 150;

/** @param {string} text @returns {import('./context.js').PageInstance} */
const notice = (text) => ({ el: ui.Empty({ text }) });

/**
 * @param {object} o
 * @param {readonly import('./context.js').PageDef[]} o.pages
 * @param {ReturnType<typeof ui.Shell>} o.shell
 * @param {ReturnType<typeof ui.Nav>} o.nav
 * @param {import('./services.js').Services} o.services
 * @param {{ close: () => void, open: (e: import('../api/types.js').Entry) => void, showInConsole: (e: import('../api/types.js').Entry) => void, isConsoleOpen: () => boolean, setSubject: (e: import('../api/types.js').Entry) => void }} o.panels
 */
export function createPageHost({ pages, shell, nav, services, panels }) {
  /** @type {import('./context.js').AppContext['openEntry']} */
  const openEntry = (e) => (panels.isConsoleOpen() ? panels.setSubject(e) : panels.open(e));
  return createRouter({
    pages,
    onNavigate: (next) => {
      shell.setTitle(next.title, next.hint);
      nav.setCurrent(next.id);
      panels.close();
    },
    place: (node) => {
      shell.view.replaceChildren(...(node ? [node] : []));
      shell.view.scrollTop = 0;
      if (node instanceof Element) node.setAttribute('data-enter', 'page');
    },
    transition: (run) => (motionFull() && typeof document.startViewTransition === 'function' ? void document.startViewTransition(run) : run()),
    async mount({ page, params }) {
      const wait = clock().setTimeout(() => shell.view.replaceChildren(ui.Skeleton()), SKELETON_DELAY_MS);
      try {
        if (!page.load) return notice(t('app.page_not_built'));
        const mod = await page.load();
        return await mod.render({ ...services, ...services.env, params, openEntry, showInConsole: panels.showInConsole, onWrite: () => void services.needs.refresh() });
      } catch (e) {
        return notice(e instanceof Error && e.message ? e.message : t('app.page_load_failed'));
      } finally {
        clock().clearTimeout(wait);
      }
    },
  });
}
