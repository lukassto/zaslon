/**
 * Time source for every component with a timer, so logic tests can run on a fake clock.
 * @typedef {object} Clock
 * @property {() => number} now
 * @property {(fn: () => void, ms: number) => unknown} setTimeout
 * @property {(id: unknown) => void} clearTimeout
 * @property {(fn: () => void, ms: number) => unknown} setInterval
 * @property {(id: unknown) => void} clearInterval
 */

/** @type {Clock} */
const realClock = {
  now: () => Date.now(),
  setTimeout: (fn, ms) => globalThis.setTimeout(fn, ms),
  clearTimeout: (id) => globalThis.clearTimeout(/** @type {number} */ (id)),
  setInterval: (fn, ms) => globalThis.setInterval(fn, ms),
  clearInterval: (id) => globalThis.clearInterval(/** @type {number} */ (id)),
};

let active = realClock;

/** @returns {Clock} */
export function clock() {
  return active;
}

/**
 * @param {Clock} next
 * @returns {() => void} Restores the previous clock.
 */
export function useClock(next) {
  const previous = active;
  active = next;
  return () => {
    active = previous;
  };
}
