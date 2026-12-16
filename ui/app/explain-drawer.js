/** The explain drawer: the same explanation as the console shows, in a side panel over the page. */
import { toggleState } from '../lib/dom.js';
import { t } from '../lib/i18n.js';
import { ui } from '../index.js';

/**
 * @param {{ api: import('../api/api.js').Api, go: import('./context.js').AppContext['go'], onConsole: (entry: import('../api/types.js').Entry) => void }} o
 */
export function createExplainDrawer({ api, go, onConsole }) {
  /** @type {import('../api/types.js').Entry | null} */ let subject = null;
  /** @param {string | null} id Marks the rows of this entry as the opened ones. */
  const mark = (id) => {
    for (const r of document.querySelectorAll('.z-feedrow')) toggleState(/** @type {HTMLElement} */ (r), 'sel', r.getAttribute('data-id') === id);
  };
  const build = () => ui.Drawer({
    title: t('console.drawer.title'),
    linkLabel: t('console.drawer.open_in_console'),
    onLink: () => {
      const e = subject;
      drawer.close();
      if (e) onConsole(e);
    },
    onClose: () => mark(null),
  });
  let drawer = build();
  /** @param {import('../api/types.js').Entry} entry */
  async function show(entry) {
    subject = entry;
    const ex = await api.explain(entry.id);
    if (!ex) return;
    drawer.body.replaceChildren(ui.Explain({ explanation: ex, onRule: (id) => go('rules', { rule: id }), onSession: (id) => go('sessions', { session: id }), onSuggest: (x) => go('approvals', { suggest: x.id }), onMakeRule: (x) => { drawer.close(); go('rules', { from: x.id }); } }));
    drawer.open();
    mark(entry.id);
  }
  return {
    get el() {
      return drawer.el;
    },
    close: () => drawer.close(),
    open: show,
    /** Builds the drawer again in the active language, with the open explanation if there was one, and swaps it into the page. */
    async relabel() {
      const wasOpen = drawer.isOpen();
      const old = drawer.el;
      drawer = build();
      old.replaceWith(drawer.el);
      if (wasOpen && subject) await show(subject);
    },
  };
}
