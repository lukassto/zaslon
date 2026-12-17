/** Connects the key handler to the app: chords, the stack letters, the console key and activity tracking for the guard. */
import { moveRow } from './rows.js';
import { createKeyHandler } from './keys.js';
import { showKeyboardHelp } from './keyboard-help.js';

const DAY_MS = 86400000;
const ACTIVITY_EVENTS = Object.freeze(['click', 'keydown', 'mousemove']);

/**
 * @param {object} o
 * @param {readonly import('./context.js').PageDef[]} o.pages
 * @param {import('./services.js').Services} o.services
 * @param {{ instance: () => import('./context.js').PageInstance | null }} o.router
 * @param {import('./console-controller.js').ConsoleController} o.consoleCtl
 * @param {{ close: () => void }} o.drawer
 * @param {{ open: () => Promise<void> }} o.palette
 * @param {Element} o.view
 * @returns {() => void} Detaches every listener.
 */
export function createKeyBindings({ pages, services, router, consoleCtl, drawer, palette, view }) {
  const consoleKey = async () => {
    if (consoleCtl.isOpen()) return consoleCtl.pane.close();
    const first = (await services.api.audit({ rangeMs: DAY_MS, limit: 1 })).rows[0];
    const subject = router.instance()?.consoleSubject?.() ?? consoleCtl.subject() ?? first;
    if (subject) consoleCtl.show(subject);
    return undefined;
  };
  const handler = createKeyHandler({
    palette: () => void palette.open(),
    goKey: (k) => { const p = pages.find((x) => x.key === k); if (p) services.go(p.id); },
    search: () => { const page = router.instance(); if (page?.focusSearch) page.focusSearch(); else void palette.open(); },
    tryCommand: () => services.go('rules', { try: '1' }),
    help: () => void showKeyboardHelp(pages),
    moveRow: (dir) => moveRow(view, dir),
    toggleConsole: () => consoleCtl.toggle(),
    consoleKey: () => void consoleKey(),
    escape: () => (!consoleCtl.isOpen() || consoleCtl.pane.dock() !== 'drawer' ? drawer.close() : consoleCtl.pane.close()),
    stackKey: (k) => router.instance()?.handleKey?.(k) ?? false,
  });
  const touch = () => services.guard.touch();
  window.addEventListener('keydown', handler, true);
  for (const type of ACTIVITY_EVENTS) document.addEventListener(type, touch, { passive: true });
  return () => {
    window.removeEventListener('keydown', handler, true);
    for (const type of ACTIVITY_EVENTS) document.removeEventListener(type, touch);
  };
}
