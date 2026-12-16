/**
 * Global keyboard: Cmd/Ctrl K, `g` chords, `/`, `t`, `?`, `j` and `k`, `c` and `~`, Escape, and the letters of the
 * Needs-you stack. Typing in a field or an open dialog switches every letter key off.
 */
import { clock } from '../lib/clock.js';

/** A chord letter must follow `g` within this time. */
export const CHORD_MS = 1200;

/** @param {EventTarget | null} t */
function typing(t) {
  return t instanceof HTMLElement && (/^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName) || t.isContentEditable);
}

/**
 * @typedef {object} KeyActions
 * @property {() => void} palette
 * @property {(page: string) => void} goKey Called with the chord letter.
 * @property {() => void} search
 * @property {() => void} tryCommand
 * @property {() => void} help
 * @property {(dir: 1 | -1) => void} moveRow
 * @property {() => void} toggleConsole
 * @property {() => void} consoleKey The `c` key.
 * @property {() => void} escape
 * @property {(key: string) => boolean} stackKey Letters of the Needs-you stack; true when it used the key.
 */

/**
 * @param {KeyboardEvent} e
 * @returns {boolean} Whether the key is for the page: no modifier, no field, no open dialog.
 */
function free(e) {
  return !(e.metaKey || e.ctrlKey || e.altKey || typing(e.target) || document.querySelector('dialog[open]'));
}

/**
 * @param {KeyActions} a
 * @returns {(e: KeyboardEvent) => void} The listener; the caller attaches it in the capture phase.
 */
export function createKeyHandler(a) {
  let chordAt = 0;
  return (e) => {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      a.palette();
    } else if (!free(e)) return;
    else if (e.key === 'Escape') a.escape();
    else if (chordAt && clock().now() - chordAt < CHORD_MS) {
      chordAt = 0;
      a.goKey(e.key);
      e.preventDefault();
    } else if (e.key === 'g') chordAt = clock().now();
    else if (single(e, a)) e.preventDefault();
  };
}

/** @type {readonly [RegExp, keyof KeyActions][]} Keys that map straight to one action. */
const SINGLE = Object.freeze([[/^[~`]$/, 'toggleConsole'], [/^\/$/, 'search'], [/^t$/, 'tryCommand'], [/^\?$/, 'help'], [/^[cC]$/, 'consoleKey']]);

/**
 * @param {KeyboardEvent} e
 * @param {KeyActions} a
 * @returns {boolean}
 */
function single(e, a) {
  const k = e.key;
  const hit = SINGLE.find(([re]) => re.test(k));
  if (hit) {
    /** @type {() => void} */ (a[hit[1]])();
    return true;
  }
  if (k === 'j' || k === 'k') {
    a.moveRow(k === 'j' ? 1 : -1);
    return true;
  }
  return a.stackKey(k);
}
