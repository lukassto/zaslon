/**
 * Where a write button asks the app what to do while changes are off. The catalogue has no knowledge of the write
 * guard, so the app registers one gate at start and a `Button` with `write` consults it on every click. Without a gate
 * (a gallery, a component test) a click goes straight through.
 */

/**
 * @typedef {object} WriteGate
 * @property {() => boolean} armed Whether changes are enabled right now.
 * @property {(resume: () => void) => void} need Explains that changes are off and offers to enable them; calls `resume` once they are on.
 */

/** @type {WriteGate | null} */
let gate = null;

/** @param {WriteGate | null} next */
export function setWriteGate(next) {
  gate = next;
}

/** @returns {WriteGate | null} */
export function writeGate() {
  return gate;
}
