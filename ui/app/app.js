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
import { createPageHost } from './page-host.js';
import { createPalette } from './palette-controller.js';
import { PAGES } from './registry.js';
import { createServices } from './services.js';
import { bootI18n } from './i18n-boot.js';
import { bootTheme } from './theme-boot.js';

/** The doctor's hook checks: `host.hook.pre`, `host.hook.post` and their kin (the fake names its one check `hook`). */
const HOOK_CHECK = /^(hook$|host\.hook\.)/;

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
 * @param {AppOptions} options
 * @returns {Promise<{ go: import('./context.js').AppContext['go'], destroy: () => void }>}
 */
export async function createApp({ api, admin, env, systemLight, root, storage, pages = PAGES, dev = false, languages = () => navigator.languages }) {
  const settings = admin.settings().catch(() => null);
  const theme = await bootTheme({ admin, loadJson: env.loadJson, root: document.documentElement, systemLight, settings });
  const language = await bootI18n({ language: (await settings)?.language, loadJson: env.loadJson, storage, languages, dev, override: dev ? new URLSearchParams(window.location.search).get('lang') : null });
  const services = createServices({ api, admin, theme, env, storage, language });
  const [info, health] = await Promise.all([api.session(), api.health()]);
  const status = { product: t('app.product', { version: info.version }), hookOk: !health.checks.some((c) => HOOK_CHECK.test(c.id) && c.status === 'fail') };
  /** @type {ReturnType<typeof ui.Shell> | null} */ let shell = null;
  /** @type {ReturnType<typeof createChrome> | null} */ let chrome = null;
  const consoleCtl = new ConsoleController({ api, go: services.go, store: consoleStore(storage), onState: ({ open, dock }) => { shell?.setConsole(open, dock); chrome?.setConsoleOpen(open); } });
  const drawer = createExplainDrawer({ api, go: services.go, onConsole: (e) => consoleCtl.show(e) });
  const palette = createPalette({ api, pages, actions: { go: services.go, openEntry: (id) => void api.explain(id).then((x) => x && host.openEntry(x.entry)), enableChanges: () => void services.guard.toggle(true), armed: () => services.guard.isArmed() } });
  const makeChrome = () => createChrome({ pages, status, guard: services.guard, onSearch: () => void palette.open(), onConsole: () => consoleCtl.toggle() });
  chrome = makeChrome();
  shell = ui.Shell({ sidebar: chrome.sidebar, title: pages[0].title, hint: pages[0].hint, topActions: chrome.topActions, console: consoleCtl.pane.el, drawer: drawer.el });
  shell.setConsole(consoleCtl.isOpen(), consoleCtl.pane.dock());
  chrome.setConsoleOpen(consoleCtl.isOpen());
  services.bindArmbar(chrome.armbar);
  root.appendChild(shell.el);
  const router = createPageHost({ pages, shell, nav: /** @type {ReturnType<typeof ui.Nav>} */ ({ setCurrent: (id) => chrome?.nav.setCurrent(id) }), services, panels: { close: drawer.close, open: (e) => void drawer.open(e), showInConsole: (e) => consoleCtl.show(e), isConsoleOpen: () => consoleCtl.isOpen(), setSubject: (e) => consoleCtl.set(e) } });
  const host = { openEntry: (/** @type {import('../api/types.js').Entry} */ e) => (consoleCtl.isOpen() ? consoleCtl.set(e) : void drawer.open(e)) };
  /** Swaps in a new sidebar and top bar and hands the live state (write switch, console button, current page, badge) to them. */
  function rebuildChrome() {
    const old = chrome;
    if (!old) return;
    chrome = makeChrome();
    old.sidebar.replaceWith(chrome.sidebar);
    old.topActions.forEach((node, i) => node.replaceWith(chrome?.topActions[i] ?? node));
    old.destroy();
    services.bindArmbar(chrome.armbar);
    services.guard.repaint();
    chrome.setConsoleOpen(consoleCtl.isOpen());
    const current = router.page();
    if (current) chrome.nav.setCurrent(current.id);
    chrome.nav.setBadge(services.needs.count());
  }
  const stopNeeds = services.needs.subscribe(() => chrome?.nav.setBadge(services.needs.count()));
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
