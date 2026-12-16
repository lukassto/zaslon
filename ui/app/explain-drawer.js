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
  const drawer = ui.Drawer({
    title: t('console.drawer.title'),
    linkLabel: t('console.drawer.open_in_console'),
    onLink: () => {
      const e = subject;
      drawer.close();
      if (e) onConsole(e);
    },
    onClose: () => mark(null),
  });
  return {
    el: drawer.el,
    close: () => drawer.close(),
    /** @param {import('../api/types.js').Entry} entry */
    async open(entry) {
      subject = entry;
      const ex = await api.explain(entry.id);
      if (!ex) return;
      drawer.body.replaceChildren(ui.Explain({ explanation: ex, onRule: (id) => go('rules', { rule: id }), onSession: (id) => go('sessions', { session: id }), onSuggest: (x) => go('approvals', { suggest: x.id }) }));
      drawer.open();
      mark(entry.id);
    },
  };
}
