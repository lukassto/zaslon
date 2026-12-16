/** The command palette: loads what it ranks when it opens, so a query never waits for the server. */
import { ui } from '../index.js';
import { paletteItems } from './palette-items.js';

/**
 * @param {{ api: import('../api/api.js').Api, pages: readonly import('./context.js').PageDef[], actions: import('./palette-items.js').PaletteActions }} o
 */
export function createPalette({ api, pages, actions }) {
  /** @type {import('../api/types.js').PaletteData} */
  let data = { rules: [], sessions: [], recent: [], entries: [], synonyms: {} };
  const palette = ui.Palette({ search: (query) => paletteItems({ query, pages, data, actions }) });
  document.body.appendChild(palette.el);
  return {
    async open() {
      data = await api.paletteData();
      palette.open();
    },
    destroy: () => palette.el.remove(),
  };
}
