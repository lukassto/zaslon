/**
 * The pages of the dashboard in navigation order. Keys and icons are the design's; the texts live in the catalogue
 * under `page.<id>.*` and are read when a page is shown, so a language change reaches them. `load` imports the page
 * module on demand. A page that is not built yet has `load: null` and shows a plain notice.
 */
import { t } from '../lib/i18n.js';

/**
 * @param {string} id
 * @param {{ key: string, icon: import('../components/icon/icon.js').IconProps['name'], group: import('./context.js').PageDef['group'], load: import('./context.js').PageDef['load'], hints?: import('./context.js').PageDef['hints'] }} o `key` is the second key of the `g` chord; `group` is the sidebar group (`foot` pins the page to the bottom); `hints` are the keys the status bar shows on the page, each with the name of its text under `hint.<name>`.
 * @returns {import('./context.js').PageDef}
 */
function page(id, { key, icon, group, load, hints = [] }) {
  return {
    id,
    key,
    icon,
    group,
    hints,
    load,
    // Getters, so the text is looked up at use and follows the active language.
    get title() {
      return t(`page.${id}.title`);
    },
    get hint() {
      return t(`page.${id}.hint`);
    },
  };
}

/** @type {readonly import('./context.js').PageDef[]} */
export const PAGES = Object.freeze([
  page('overview', { key: 'o', icon: 'overview', group: 'work', load: () => import('../pages/overview.js'), hints: [['\u2190 \u2192', 'queue'], ['a', 'approve'], ['d', 'dismiss']] }),
  page('approvals', { key: 'p', icon: 'asks', group: 'work', load: () => import('../pages/approvals.js'), hints: [['j k', 'move']] }),
  page('activity', { key: 'a', icon: 'activity', group: 'work', load: () => import('../pages/activity.js'), hints: [['j k', 'move'], ['/', 'search']] }),
  page('sessions', { key: 's', icon: 'sessions', group: 'work', load: () => import('../pages/sessions.js'), hints: [['j k', 'move']] }),
  page('rules', { key: 'r', icon: 'rules', group: 'policy', load: () => import('../pages/rules.js'), hints: [['t', 'try']] }),
  page('learn', { key: 'l', icon: 'learn', group: 'policy', load: () => import('../pages/learn.js'), hints: [['a', 'approve'], ['d', 'dismiss']] }),
  page('query', { key: 'q', icon: 'query', group: 'explore', load: () => import('../pages/query.js'), hints: [['cmd+enter', 'run']] }),
  page('health', { key: 'h', icon: 'health', group: 'foot', load: () => import('../pages/health.js') }),
  page('settings', { key: ',', icon: 'settings', group: 'foot', load: () => import('../pages/settings.js') }),
]);
