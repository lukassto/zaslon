/** The parts of the frame around the pages: navigation, sidebar, the write switch, the grace chip and the console button. */
import { clock } from '../lib/clock.js';
import { h } from '../lib/dom.js';
import { formatLeft } from '../lib/format.js';
import { ui } from '../index.js';
import { formatHash } from './router.js';

const GRACE_TICK_MS = 1000;
const GRACE_TITLE = 'Confirmation is remembered for this UI session only, tied to the session cookie on the server. The terminal CLI never reuses it. Click to end it now.';

/**
 * @typedef {object} ChromeOptions
 * @property {readonly import('./context.js').PageDef[]} pages
 * @property {{ product: string, hookOk: boolean }} status
 * @property {import('./guard.js').Guard} guard
 * @property {() => void} onSearch
 * @property {() => void} onConsole
 */

/**
 * @param {ChromeOptions} o
 */
export function createChrome({ pages, status, guard, onSearch, onConsole }) {
  const nav = ui.Nav({ items: pages.map((p) => ({ id: p.id, label: p.navLabel ?? p.title, icon: p.icon, href: formatHash(p.id), key: p.key ? `g ${p.key}` : undefined })), current: pages[0].id });
  const sidebar = ui.Sidebar({ appName: 'Zaslon', nav: nav.el, searchLabel: 'Search or jump', searchKey: 'Cmd K', onSearch, status: status.hookOk ? 'hook ok' : 'hook problem', statusTone: status.hookOk ? 'ok' : 'warn', product: status.product });
  const armbar = ui.Armbar({ onToggle: (want) => void guard.toggle(want) });
  const toggle = ui.ConsoleToggle({ onClick: onConsole });
  const graceHost = h('span');
  graceHost.hidden = true;

  function paintGrace() {
    const left = guard.graceLeft();
    graceHost.hidden = left <= 0;
    graceHost.replaceChildren(...(left > 0 ? [ui.Pill({ variant: 'grace', text: `Confirmed, ${formatLeft(left)} left`, title: GRACE_TITLE, onClick: () => void guard.endGrace() })] : []));
  }
  guard.onChange(paintGrace);
  const timer = clock().setInterval(paintGrace, GRACE_TICK_MS);
  paintGrace();

  return {
    nav,
    sidebar,
    armbar,
    toggle,
    topActions: [graceHost, toggle, armbar.el],
    /** @param {boolean} open */
    setConsoleOpen(open) {
      toggle.setAttribute('aria-pressed', String(open));
    },
    destroy() {
      clock().clearInterval(timer);
    },
  };
}
