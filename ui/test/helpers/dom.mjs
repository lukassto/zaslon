// Installs a happy-dom window as the global DOM for component tests and gives tests a fake clock.
import { Window } from 'happy-dom';
import { useClock } from '../../lib/clock.js';

const GLOBALS = ['document', 'window', 'Node', 'Element', 'HTMLElement', 'HTMLDialogElement', 'HTMLInputElement', 'HTMLAnchorElement', 'SVGElement', 'Event', 'KeyboardEvent', 'MouseEvent', 'matchMedia'];

/**
 * @param {{ reducedMotion?: boolean, motion?: 'full' | 'reduced' | 'off' }} [options]
 * @returns {{ window: Window, restore: () => void }}
 */
export function installDom({ reducedMotion = false, motion } = {}) {
  const window = new Window({ url: 'http://localhost/' });
  const saved = new Map(GLOBALS.map((k) => [k, /** @type {any} */ (globalThis)[k]]));
  for (const k of GLOBALS) {
    if (k === 'window') /** @type {any} */ (globalThis).window = window;
    else if (k === 'matchMedia') /** @type {any} */ (globalThis).matchMedia = (/** @type {string} */ q) => ({ matches: reducedMotion && q.includes('prefers-reduced-motion'), media: q, addEventListener() {}, removeEventListener() {} });
    else /** @type {any} */ (globalThis)[k] = /** @type {any} */ (window)[k];
  }
  if (motion) window.document.documentElement.dataset.motion = motion;
  return {
    window,
    restore() {
      for (const [k, v] of saved) /** @type {any} */ (globalThis)[k] = v;
      window.close();
    },
  };
}

/**
 * A clock that only moves when the test says so. Timers fire in time order.
 * @returns {import('../../lib/clock.js').Clock & { tick: (ms: number) => void, pending: () => number, restore: () => void }}
 */
export function fakeClock() {
  let now = 1_700_000_000_000;
  let nextId = 1;
  /** @type {Map<number, { at: number, fn: () => void, every?: number }>} */
  const timers = new Map();
  const api = {
    now: () => now,
    setTimeout(/** @type {() => void} */ fn, /** @type {number} */ ms) {
      timers.set(nextId, { at: now + ms, fn });
      return nextId++;
    },
    clearTimeout(/** @type {unknown} */ id) {
      timers.delete(/** @type {number} */ (id));
    },
    setInterval(/** @type {() => void} */ fn, /** @type {number} */ ms) {
      timers.set(nextId, { at: now + ms, fn, every: ms });
      return nextId++;
    },
    clearInterval(/** @type {unknown} */ id) {
      timers.delete(/** @type {number} */ (id));
    },
    tick(/** @type {number} */ ms) {
      const end = now + ms;
      for (;;) {
        const due = [...timers.entries()].filter(([, t]) => t.at <= end).sort((a, b) => a[1].at - b[1].at)[0];
        if (!due) break;
        const [id, t] = due;
        now = t.at;
        if (t.every) t.at += t.every;
        else timers.delete(id);
        t.fn();
      }
      now = end;
    },
    pending: () => timers.size,
    restore: () => {},
  };
  api.restore = useClock(api);
  return api;
}

/**
 * @param {Element} el
 * @param {string} type
 * @param {object} [init]
 */
export function fire(el, type, init = {}) {
  el.dispatchEvent(new window.Event(type, { bubbles: true, cancelable: true, ...init }));
}

/**
 * @param {Element} el
 * @param {string} key
 */
export function press(el, key) {
  const e = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true });
  el.dispatchEvent(e);
  return e;
}
