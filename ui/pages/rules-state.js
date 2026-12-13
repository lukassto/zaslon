/** The draft policy text the Rules page parts share: the editor writes it, the try box and the replay read it. */

/** @param {string} initial */
export function createDraft(initial) {
  let text = initial;
  let valid = true;
  /** @type {Set<(source: string) => void>} */
  const listeners = new Set();
  return {
    text: () => text,
    valid: () => valid,
    /** @param {string} next @param {string} [source] Who changed it, so that one part does not redraw itself. */
    set(next, source = '') {
      text = next;
      for (const fn of listeners) fn(source);
    },
    /** @param {boolean} ok */
    setValid(ok) {
      valid = ok;
    },
    /** @param {(source: string) => void} fn */
    onChange(fn) {
      listeners.add(fn);
    },
  };
}
