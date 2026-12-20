import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { syncParams } from '../lib/urlstate.js';
import { suggestionsPane } from './learn-card.js';
import { heldPane, historyPane } from './learn-lists.js';
import { Loaded } from './kit.js';

/** Tab ids in order; the label is `learn.tab.<id>`. */
export const TABS = Object.freeze(['suggestions', 'held', 'history']);

/**
 * Learn: what Zaslon would learn from the person's answers, as tabs. Suggestions shows one card at a time with the
 * exact approval that Approve would create; Held back lists patterns that are not suggested yet; History lists what
 * came of earlier suggestions. The tab is in the route (`?tab=`).
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx) {
  /** @type {ReturnType<typeof suggestionsPane> | null} */
  let pane = null;
  let tab = TABS.includes(ctx.params.tab) ? ctx.params.tab : 'suggestions';
  let reload = async () => {};
  const body = Loaded(() => ctx.admin.learn(), (state) => {
    pane?.destroy();
    pane = null;
    const host = ui.Stack({ children: [] });
    /** @type {Record<string, () => Node>} */
    const panes = {
      suggestions: () => (pane = suggestionsPane(ctx, { suggestions: state.suggestions, reload: () => void reload() })).el,
      held: () => heldPane(state.held_back),
      history: () => historyPane(state),
    };
    const open = (/** @type {string} */ id) => {
      if (id !== 'suggestions') { pane?.destroy(); pane = null; }
      tab = id;
      syncParams('learn', { tab: id === 'suggestions' ? '' : id });
      host.replaceChildren(panes[id]());
    };
    const badges = { suggestions: state.suggestions.length, held: state.held_back.length, history: 0 };
    const tabs = ui.Tabs({ items: TABS.map((id) => ({ id, label: t(`learn.tab.${id}`), badge: badges[/** @type {'held'} */ (id)] })), value: tab, onChange: open });
    host.replaceChildren(panes[tab]());
    return ui.Stack({ gap: 'lg', measure: 'reading', children: [ui.Stack({ dir: 'row', gap: 'sm', children: [tabs.el] }), host] });
  });
  reload = body.reload;
  const onKey = (/** @type {KeyboardEvent} */ e) => {
    const typing = /^(INPUT|TEXTAREA|SELECT)$/.test((/** @type {HTMLElement} */ (e.target)).tagName);
    if (typing || e.metaKey || e.ctrlKey || e.altKey || document.querySelector('dialog[open]')) return;
    pane?.handleKey(e.key);
  };
  document.addEventListener('keydown', onKey);
  return { el: body.el, destroy() { document.removeEventListener('keydown', onKey); pane?.destroy(); } };
}
