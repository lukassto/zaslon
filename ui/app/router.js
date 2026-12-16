/** Hash routing: `#/activity?rule=git.push-force`. Pure helpers plus a small router that swaps one page for another. */

/**
 * @param {string} hash
 * @returns {{ id: string, params: Record<string, string> }}
 */
export function parseHash(hash) {
  const m = /^#\/([a-z]+)(?:\?(.*))?$/.exec(hash);
  /** @type {Record<string, string>} */
  const params = {};
  for (const [k, v] of new URLSearchParams(m?.[2] ?? '')) params[k] = v;
  return { id: m?.[1] ?? '', params };
}

/**
 * @param {string} id
 * @param {Record<string, string>} [params]
 * @returns {string}
 */
export function formatHash(id, params = {}) {
  const q = new URLSearchParams(params).toString();
  return `#/${id}${q ? `?${q}` : ''}`;
}

/**
 * @typedef {object} RouterOptions
 * @property {readonly import('./context.js').PageDef[]} pages The first one is the default route.
 * @property {(route: { page: import('./context.js').PageDef, params: Record<string, string>, first: boolean }) => Promise<import('./context.js').PageInstance | null>} mount Builds the page; null when it is not available.
 * @property {(page: import('./context.js').PageDef, params: Record<string, string>) => void} onNavigate Called before the page is built, for the title and the nav.
 * @property {(node: Node | null) => void} place Puts the page into the view; null clears it.
 * @property {(run: () => void) => void} [transition] Wraps the swap, for view transitions.
 */

/**
 * @param {RouterOptions} options
 */
export function createRouter({ pages, mount, onNavigate, place, transition = (run) => run() }) {
  /** @type {import('./context.js').PageInstance | null} */
  let current = null;
  let serial = 0;
  let first = true;
  /** @type {import('./context.js').PageDef} */
  let currentPage = pages[0];

  async function swap() {
    const { id, params } = parseHash(window.location.hash);
    const page = pages.find((p) => p.id === id) ?? pages[0];
    const mine = ++serial;
    onNavigate(page, params);
    currentPage = page;
    const instance = await mount({ page, params, first });
    if (mine !== serial) {
      instance?.destroy?.();
      return;
    }
    const run = () => {
      current?.destroy?.();
      place(instance?.el ?? null);
      current = instance;
    };
    if (first) run();
    else transition(run);
    first = false;
  }

  return {
    start() {
      const go = () => void swap();
      window.addEventListener('hashchange', go);
      go();
      return () => window.removeEventListener('hashchange', go);
    },
    /** Builds the open page again, for a change that the page only reads while it renders (the language). */
    refresh: () => void swap(),
    page: () => currentPage,
    instance: () => current,
  };
}
