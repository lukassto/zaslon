/** The command palette: loads what it ranks when it opens, so a query never waits for the server. */
import { ui } from '../index.js';
import { decisionItems, paletteItems } from './palette-items.js';

/**
 * @param {{ api: import('../api/api.js').Api, pages: readonly import('./context.js').PageDef[], actions: import('./palette-items.js').PaletteActions }} o
 */
export function createPalette({ api, pages, actions }) {
  /** @type {import('../api/types.js').PaletteData} */
  let data = { rules: [], sessions: [], recent: [], entries: [], synonyms: {} };
  const palette = ui.Palette({
    search: (query) => paletteItems({ query, pages, data, actions }),
    // Decisions are found on the server, the way the old Search page found them: the words resolve to rules, then to the calls those rules decided.
    searchMore: async (query) => decisionItems(await api.search(query, 'rule'), actions),
  });
  document.body.appendChild(palette.el);
  return {
    /** @param {string} [query] Text to start with, for a link that carries a search. */
    async open(query = '') {
      data = await api.paletteData();
      palette.open(query);
    },
    destroy: () => palette.el.remove(),
  };
}
