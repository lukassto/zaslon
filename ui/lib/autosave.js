import { clock } from './clock.js';

/** How long the last edit rests before it is saved: long enough to finish a number, short enough to feel immediate. */
export const AUTOSAVE_MS = 900;

/**
 * Saves after the person stopped editing. One save runs at a time, and an edit that arrives while it runs schedules the
 * next one, so no keystroke is lost and no two confirmations open together.
 * @param {() => Promise<unknown>} run Saves what changed; does nothing when nothing did.
 * @param {number} [delay]
 * @returns {{ schedule: () => void, flush: () => Promise<void>, cancel: () => void }}
 */
export function createAutosave(run, delay = AUTOSAVE_MS) {
  /** @type {unknown} */ let timer = null;
  let running = false;
  let again = false;
  const cancel = () => {
    if (timer !== null) clock().clearTimeout(timer);
    timer = null;
  };
  async function flush() {
    cancel();
    if (running) {
      again = true;
      return;
    }
    running = true;
    try {
      await run();
    } finally {
      running = false;
      if (again) {
        again = false;
        schedule();
      }
    }
  }
  function schedule() {
    cancel();
    timer = clock().setTimeout(() => void flush(), delay);
  }
  return { schedule, flush, cancel };
}
