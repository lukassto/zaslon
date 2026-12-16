/**
 * The pages of the dashboard in navigation order. Keys and icons are the design's; the texts live in the catalogue
 * under `page.<id>.*` and are read when a page is shown, so a language change reaches them. `load` imports the page
 * module on demand. A page that is not built yet has `load: null` and shows a plain notice.
 */
import { t } from '../lib/i18n.js';

/**
 * @param {string} id
 * @param {{ key: string, icon: import('../components/icon/icon.js').IconProps['name'], load: import('./context.js').PageDef['load'], navLabel?: boolean }} o `key` is the second key of the `g` chord; `navLabel`: the nav entry has a longer label than the title.
 * @returns {import('./context.js').PageDef}
 */
function page(id, { key, icon, load, navLabel = false }) {
  return {
    id,
    key,
    icon,
    load,
    // Getters, so the text is looked up at use and follows the active language.
    get title() {
      return t(`page.${id}.title`);
    },
    get hint() {
      return t(`page.${id}.hint`);
    },
    get navLabel() {
      return navLabel ? t(`page.${id}.nav_label`) : undefined;
    },
  };
}

/** @type {readonly import('./context.js').PageDef[]} */
export const PAGES = Object.freeze([
  page('overview', { key: 'o', icon: 'overview', load: () => import('../pages/overview.js') }),
  page('activity', { key: 'a', icon: 'activity', load: () => import('../pages/activity.js') }),
  page('approvals', { key: 'p', icon: 'asks', load: () => import('../pages/approvals.js'), navLabel: true }),
  page('learn', { key: 'l', icon: 'learn', load: () => import('../pages/learn.js') }),
  page('query', { key: 'q', icon: 'query', load: () => import('../pages/query.js') }),
  page('rules', { key: 'r', icon: 'rules', load: () => import('../pages/rules.js'), navLabel: true }),
  page('sessions', { key: 's', icon: 'sessions', load: () => import('../pages/sessions.js') }),
  page('search', { key: 'f', icon: 'search', load: () => import('../pages/search.js') }),
  page('health', { key: 'h', icon: 'health', load: () => import('../pages/health.js') }),
  page('settings', { key: ',', icon: 'settings', load: () => import('../pages/settings.js') }),
]);
