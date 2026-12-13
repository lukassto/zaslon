/**
 * The pages of the dashboard in navigation order. The text, keys and icons are the design's; `load` imports the
 * page module on demand. A page that is not built yet has `load: null` and shows a plain notice.
 */

/** @type {readonly import('./context.js').PageDef[]} */
export const PAGES = Object.freeze([
  { id: 'overview', title: 'Overview', key: 'o', icon: 'overview', hint: 'Decisions that can wait come first, one at a time. Everything else is quiet and below. Approving needs Enable changes.', load: () => import('../pages/overview.js') },
  { id: 'activity', title: 'Activity', key: 'a', icon: 'activity', hint: 'Audit with facets. Click a row to explain. Read-only, export is a download.', load: () => import('../pages/activity.js') },
  { id: 'approvals', title: 'Approvals', navLabel: 'Asks and approvals', key: 'p', icon: 'asks', hint: 'Scoped releases with countdown, typed approvals, revoke with undo. Writes need Enable changes.', load: () => import('../pages/approvals.js') },
  { id: 'learn', title: 'Learn', key: 'l', icon: 'learn', hint: 'One suggestion at a time, with the full case. Approve needs Enable changes.', load: () => import('../pages/learn.js') },
  { id: 'query', title: 'Query', key: 'q', icon: 'query', hint: 'SQL over the read-only search index. Read-only, nothing here can write.', load: () => import('../pages/query.js') },
  { id: 'rules', title: 'Rules and policy', key: 'r', icon: 'rules', hint: 'Browse packs, try a command, draft with an agent, edit policy, replay 14 days. Saving needs Enable changes.', load: () => import('../pages/rules.js') },
  { id: 'sessions', title: 'Sessions and taint', key: 's', icon: 'sessions', hint: 'One lane per session. Tainted sessions never get releases. Read-only, release is a write.', load: () => import('../pages/sessions.js') },
  { id: 'search', title: 'Search', key: 'f', icon: 'search', hint: 'Rules, shapes and reasons. Results group by rule or session. Read-only.', load: () => import('../pages/search.js') },
  { id: 'health', title: 'Health', key: 'h', icon: 'health', hint: 'doctor, hook latency, diagnostic log. Read-only, fixes are commands.', load: () => import('../pages/health.js') },
  { id: 'settings', title: 'Settings', key: ',', icon: 'settings', hint: 'Tabs: general, theme, approvals, security, data, about. Arrow keys or 1 to 6.', load: () => import('../pages/settings.js') },
]);
