/** The parts of the frame around the pages: sidebar with its navigation and foot, the status bar and the write banner. */
import { clock } from '../lib/clock.js';
import { formatAgo, formatLeft } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { ui } from '../index.js';
import { formatHash } from './router.js';
import { statusOf } from './health-status.js';

const TICK_MS = 1000;
const HEALTH_MS = 60000;
/** Where the version and the docs link point: Settings, About, and the public docs of the product. */
const ABOUT = formatHash('settings', { tab: 'about' });
const DOCS = 'https://github.com/lukassto/zaslon/tree/main/docs';
/** The groups of the sidebar in order; a page names its group, `foot` pins it to the bottom. */
const GROUPS = Object.freeze(['work', 'policy', 'explore']);

/**
 * @typedef {object} ChromeOptions
 * @property {readonly import('./context.js').PageDef[]} pages
 * @property {{ version: string }} product
 * @property {import('./guard.js').Guard} guard
 * @property {import('../api/api.js').Api} api
 * @property {ReturnType<typeof import('../lib/theme.js').createTheme>} theme
 * @property {(mode: string) => void} onMode Called after the sidebar switched the look, so the choice can be kept in this browser.
 * @property {() => void} onSearch
 * @property {() => void} onConsole
 * @property {() => void} onHelp
 */

/** @param {import('./context.js').PageDef} page @returns {import('../components/nav/nav.js').NavItem} */
const item = (page) => ({ id: page.id, label: page.title, icon: page.icon, href: formatHash(page.id), key: page.key ? `g ${page.key}` : undefined });

/** @param {readonly import('./context.js').PageDef[]} pages */
function navOf(pages) {
  return ui.Nav({
    groups: GROUPS.map((id) => ({ id, label: t(`nav.group.${id}`), items: pages.filter((p) => p.group === id).map(item) })),
    bottom: pages.filter((p) => p.group === 'foot').map(item),
    current: pages[0].id,
  });
}

/**
 * What the guard drives: the switch, the idle time and the banner.
 * @param {ReturnType<typeof ui.StatusBar>} bar
 * @param {ReturnType<typeof ui.Banner>} banner
 */
function writeViewOf(bar, banner) {
  return {
    /** @param {boolean} armed */
    setArmed(armed) {
      bar.setArmed(armed);
      banner.show(armed);
    },
    /** @param {string} text */
    setIdle(text) {
      bar.setIdle(text);
      banner.setLeft(`(${text})`);
    },
    nudge: () => bar.nudge(),
  };
}

/**
 * The status bar and sidebar lines that change over time: grace time, last event, hook latency and the doctor result.
 * @param {{ guard: ChromeOptions['guard'], api: ChromeOptions['api'], nav: ReturnType<typeof ui.Nav>, sidebar: ReturnType<typeof ui.Sidebar>, bar: ReturnType<typeof ui.StatusBar> }} o
 */
function statusFeed({ guard, api, nav, sidebar, bar }) {
  let lastEvent = 0;
  let hookMs = /** @type {number | null} */ (null);
  function paintGrace() {
    const left = guard.graceLeft();
    bar.setGrace(left > 0 ? t('nav.grace.text', { left: formatLeft(left) }) : null, t('nav.grace.title'));
  }
  function paintLast() {
    bar.setLast(lastEvent ? t('statusbar.last_event', { ago: formatAgo(lastEvent, clock().now()) }) : null);
    bar.setHook(hookMs === null ? null : t('statusbar.hook', { ms: hookMs.toFixed(1) }));
  }
  /** @param {import('../api/types.js').Health} health The doctor result drives the dot of Health and the line in the foot. */
  function paintHealth(health) {
    const tone = statusOf(health);
    nav.setHealth(tone);
    sidebar.setStatus(tone, t(`sidebar.status.${tone}`, { n: tone === 'fail' ? health.summary.fail : health.summary.warn }));
    hookMs = health.latency.p50_ms;
    paintLast();
  }
  return {
    paintGrace,
    paintLast,
    /** @param {number} ts */
    seen(ts) {
      lastEvent = ts;
      paintLast();
    },
    async refreshHealth() {
      try {
        paintHealth(await api.health());
      } catch {
        // The status stays as it was; Health shows the error when it is opened.
      }
    },
  };
}

/**
 * @param {ChromeOptions} o
 */
export function createChrome({ pages, product, guard, api, theme, onMode, onSearch, onConsole, onHelp }) {
  const nav = navOf(pages);
  const dark = () => theme.resolvedMode() === 'dark';
  const sidebar = ui.Sidebar({
    appName: theme.get().appName, nav: nav.el, onSearch, version: `v${product.version}`, versionHref: ABOUT, docsHref: DOCS, onHelp,
    onTheme: () => {
      const next = dark() ? 'light' : 'dark';
      theme.setMode(next);
      onMode(next);
    },
  });
  const banner = ui.Banner({ onTurnOff: () => void guard.toggle(false) });
  const bar = ui.StatusBar({ onWrite: (want) => void guard.toggle(want), onConsole, onGrace: () => void guard.endGrace() });
  function paintTheme() {
    sidebar.setTheme(dark());
  }
  const stopTheme = theme.onChange(paintTheme);
  paintTheme();
  const feed = statusFeed({ guard, api, nav, sidebar, bar });
  guard.onChange(feed.paintGrace);
  const timers = [clock().setInterval(() => { feed.paintGrace(); feed.paintLast(); }, TICK_MS), clock().setInterval(() => void feed.refreshHealth(), HEALTH_MS)];
  feed.paintGrace();
  void feed.refreshHealth();
  const stopWatch = api.watch((e) => {
    if (e.type === 'entry') {
      feed.seen(e.entry.ts);
    }
  });

  return {
    nav,
    sidebar: sidebar.el,
    statusbar: bar.el,
    banner: banner.el,
    writeView: writeViewOf(bar, banner),
    /** @param {boolean} open */
    setConsoleOpen: (open) => bar.setConsoleOpen(open),
    /** @param {import('./context.js').PageDef | null} page The open page, or none for an address that matches no page. */
    setPage(page) {
      nav.setCurrent(page?.id ?? '');
      bar.setHints((page?.hints ?? []).map(([key, name]) => [key, t(`hint.${name}`)]));
    },
    /** @param {{ count: () => number, countOf: (type: string) => number }} needs The badges of Approvals and Learn. */
    setCounts(needs) {
      nav.setBadge(needs.count());
      nav.setLearn(needs.countOf('learn'));
    },
    destroy() {
      for (const timer of timers) clock().clearInterval(timer);
      stopWatch();
      stopTheme();
    },
  };
}
