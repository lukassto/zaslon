/**
 * The dashboard application: builds the frame from the catalogue, routes between pages, and wires the console, the
 * explain drawer, the command palette, the keyboard and the write guard to the API. `createApp` takes everything it
 * talks to as arguments, so tests run it against the fake API and a fake clock.
 */
import { ui } from '../index.js';
import { i18n, t } from '../lib/i18n.js';
import { createChrome } from './chrome.js';
import { ConsoleController } from './console-controller.js';
import { createExplainDrawer } from './explain-drawer.js';
import { createKeyBindings } from './key-bindings.js';
import { showKeyboardHelp } from './keyboard-help.js';
import { formatHash } from './router.js';
import { createPageHost } from './page-host.js';
import { createPalette } from './palette-controller.js';
import { PAGES } from './registry.js';
import { createServices } from './services.js';
import { bootI18n } from './i18n-boot.js';
import { bootTheme } from './theme-boot.js';

/**
 * @typedef {object} AppOptions
 * @property {import('../api/api.js').Api} api
 * @property {import('../api/admin.js').AdminApi} admin
 * @property {import('./services.js').Env} env
 * @property {() => boolean} systemLight Whether the system asks for a light look.
 * @property {Element} root Where the frame goes.
 * @property {import('./services.js').Services['storage']} storage
 * @property {readonly import('./context.js').PageDef[]} [pages]
 * @property {boolean} [dev] Fake mode: the pseudo-locale may be chosen, and a missing translation is logged.
 * @property {() => readonly string[]} [languages] The browser's languages, for the `system` setting.
 */

/** Where the look chosen with the sidebar button is kept. */
const MODE_KEY = 'zaslon-ui-mode';

/** @param {import('./services.js').Services['storage']} storage @returns {import('./console-controller.js').ConsoleOptions['store']} */
function consoleStore(storage) {
  return {
    get() {
      try {
        const v = JSON.parse(storage.get('zaslon-ui-console') ?? 'null');
        return v ? { open: Boolean(v.open), dock: v.dock === 'drawer' ? 'drawer' : 'split' } : null;
      } catch {
        return null;
      }
    },
    set: (state) => storage.set('zaslon-ui-console', JSON.stringify(state)),
  };
}

/**
 * The Search page is gone: its address opens the command palette with the words, which finds the same decisions.
 * @param {string} home
 * @param {{ open: (query?: string) => unknown }} palette
 */
function searchRedirect(home, palette) {
  return (/** @type {{ id: string, params: Record<string, string> }} */ route) => (route.id === 'search' ? { hash: formatHash(home), then: () => void palette.open(route.params.q ?? '') } : null);
}

/** The look chosen with the sidebar button is kept in this browser; saving a theme is the separate, confirmed write of Settings. */
function keepMode(/** @type {any} */ theme, /** @type {any} */ storage) {
  const kept = storage.get(MODE_KEY);
  if (kept && kept !== theme.get().mode && ['dark', 'light'].includes(kept)) theme.setMode(kept);
}

/**
 * @param {AppOptions} options
 * @returns {Promise<{ go: import('./context.js').AppContext['go'], destroy: () => void }>}
 */
export async function createApp({ api, admin, env, systemLight, root, storage, pages = PAGES, dev = false, languages = () => navigator.languages }) {
  const settings = admin.settings().catch(() => null);
  const theme = await bootTheme({ admin, loadJson: env.loadJson, root: document.documentElement, systemLight, settings });
  const language = await bootI18n({ language: (await settings)?.language, loadJson: env.loadJson, storage, languages, dev, override: dev ? new URLSearchParams(window.location.search).get('lang') : null });
  const services = createServices({ api, admin, theme, env, storage, language });
  const info = await api.session();
  keepMode(theme, storage);
  /** @type {ReturnType<typeof ui.Shell> | null} */ let shell = null;
  /** @type {ReturnType<typeof createChrome> | null} */ let chrome = null;
  const consoleCtl = new ConsoleController({ api, go: services.go, store: consoleStore(storage), onState: ({ open, dock }) => { shell?.setConsole(open, dock); chrome?.setConsoleOpen(open); } });
  const drawer = createExplainDrawer({ api, go: services.go, onConsole: (e) => consoleCtl.show(e) });
  const palette = createPalette({ api, pages, actions: { go: services.go, openEntry: (id) => void api.explain(id).then((x) => x && host.openEntry(x.entry)), enableChanges: () => void services.guard.toggle(true), armed: () => services.guard.isArmed() } });
  const makeChrome = () => createChrome({ pages, product: { version: info.version }, guard: services.guard, api, theme, onMode: (mode) => storage.set(MODE_KEY, mode), onSearch: () => void palette.open(), onConsole: () => consoleCtl.toggle(), onHelp: () => void showKeyboardHelp(pages) });
  chrome = makeChrome();
  shell = ui.Shell({ sidebar: chrome.sidebar, title: pages[0].title, hint: pages[0].hint, statusbar: chrome.statusbar, banner: chrome.banner, console: consoleCtl.pane.el, drawer: drawer.el });
  shell.setConsole(consoleCtl.isOpen(), consoleCtl.pane.dock());
  chrome.setConsoleOpen(consoleCtl.isOpen());
  services.bindWriteView(chrome.writeView);
  root.appendChild(shell.el);
  const router = createPageHost({ pages, shell, onPage: (page) => chrome?.setPage(page), redirect: searchRedirect(pages[0].id, palette), services, panels: { close: drawer.close, open: (e) => void drawer.open(e), showInConsole: (e) => consoleCtl.show(e), isConsoleOpen: () => consoleCtl.isOpen(), setSubject: (e) => consoleCtl.set(e) } });
  const host = { openEntry: (/** @type {import('../api/types.js').Entry} */ e) => (consoleCtl.isOpen() ? consoleCtl.set(e) : void drawer.open(e)) };
  /** Swaps in a new sidebar, status bar and banner and hands the live state (write switch, console button, current page, counts) to them. */
  function rebuildChrome() {
    const old = chrome;
    if (!old) return;
    chrome = makeChrome();
    for (const part of /** @type {const} */ (['sidebar', 'statusbar', 'banner'])) old[part].replaceWith(chrome[part]);
    old.destroy();
    services.bindWriteView(chrome.writeView);
    services.guard.repaint();
    chrome.setConsoleOpen(consoleCtl.isOpen());
    chrome.setPage(router.page());
    paintCounts();
  }
  const paintCounts = () => chrome?.setCounts(services.needs);
  const stopNeeds = services.needs.subscribe(paintCounts);
  await Promise.all([services.guard.start(), services.needs.refresh()]);
  const stopRoute = router.start();
  // Dates and "ago" are written when a page renders, so a language change renders the open page again.
  // The frame was built once, so the sidebar, the top actions and the drawer are built again; the page is built again too.
  const stopLanguage = i18n.onChange(() => {
    rebuildChrome();
    void drawer.relabel();
    router.refresh();
  });
  const stopKeys = createKeyBindings({ pages, services, router, consoleCtl, drawer, palette, view: shell.view });
  const onResize = () => chrome?.nav.layout();
  window.addEventListener('resize', onResize);
  paintCounts();
  return {
    go: services.go,
    destroy() {
      for (const stop of [stopRoute, stopNeeds, stopKeys, stopLanguage]) stop();
      window.removeEventListener('resize', onResize);
      services.guard.stop();
      chrome?.destroy();
      router.instance()?.destroy?.();
      for (const part of [shell?.el, palette, services]) if (part && 'destroy' in part) part.destroy();
      shell?.el.remove();
    },
  };
}
