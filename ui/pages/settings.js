import { ui } from '../index.js';
import { PRESETS_URL, localizePresets } from '../lib/theme.js';
import { syncParams } from '../lib/urlstate.js';
import { dataPane, displayForm, securityForm } from './settings-panes.js';
import { notifyTab } from './settings-notify.js';
import { aboutTab } from './settings-about.js';
import { themeTab } from './settings-theme.js';
import { Loaded } from './kit.js';
import { t } from '../lib/i18n.js';

/** Sub-pages in order; the label is `settings.tab.<id>`, looked up when the page renders. */
export const TABS = Object.freeze(['appearance', 'notifications', 'security', 'data', 'about']);
/** The ids that older links and bookmarks use, and the sub-page that holds what they showed. */
const LEGACY = Object.freeze({ general: 'appearance', theme: 'appearance', approvals: 'security', notify: 'notifications' });

/** @param {Record<string, string>} params @returns {string} The sub-page an address asks for. */
const firstTab = ({ tab }) => (TABS.includes(tab) ? tab : /** @type {Record<string, string>} */ (LEGACY)[tab] ?? TABS[0]);

/**
 * Settings: a list of sub-pages on the left (Appearance, Notifications, Approvals and security, Data and logs, About)
 * and one form on the right. Every form saves by itself and says "Saved"; a write that changes how the guard behaves
 * asks through Enable changes first. The sub-page is in the route (`?tab=`).
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx) {
  /** @type {(() => void)[]} */
  let stops = [];
  const body = Loaded(async () => ({ s: await ctx.admin.settings(), data: localizePresets(await ctx.loadJson(PRESETS_URL)) }), ({ s, data }) => {
    /** @type {Record<string, () => { el: Node, destroy?: () => void }>} */
    const panes = {
      appearance: () => {
        const display = displayForm(ctx, s);
        const theme = themeTab(ctx, { presets: data.presets, accents: data.accents, inks: data.inks, version: s.about.version });
        return { el: ui.Stack({ gap: 'xl', children: [display.el, theme.el] }), destroy: () => { display.destroy(); theme.destroy(); } };
      },
      notifications: () => notifyTab(ctx),
      security: () => { const f = securityForm(ctx, s); return { el: f.el, destroy: f.destroy }; },
      data: () => dataPane(ctx, s),
      about: () => ({ el: aboutTab(ctx, s.about) }),
    };
    const host = ui.Stack({ children: [] });
    const open = (/** @type {string} */ id) => {
      stops.forEach((f) => f());
      const pane = panes[id]();
      stops = pane.destroy ? [pane.destroy] : [];
      host.replaceChildren(pane.el);
      syncParams('settings', { tab: id });
    };
    const current = firstTab(ctx.params);
    const tabs = ui.Tabs({ dir: 'column', items: TABS.map((id) => ({ id, label: t(`settings.tab.${id}`) })), value: current, onChange: open });
    open(current);
    return ui.Stack({ dir: 'aside', gap: 'xl', align: 'start', children: [tabs.el, host] });
  });
  return { el: body.el, destroy: () => stops.forEach((f) => f()) };
}
