import { h } from '../../lib/dom.js';

/** How many characters of an id are shown, as for a commit hash. */
export const SHORT = 7;

/**
 * @typedef {object} ShortidProps
 * @property {string} id The whole id.
 * @property {number} [length] How many characters show. The rest stays in the page, clipped, so a selection and a copy of the text still yield the whole id.
 * @property {(id: string) => void} [onCopy] Press: copies the whole id. Without it the id is plain text.
 */

/**
 * An id the way a commit hash is shown: the first characters in monospace, the whole id in the tooltip, and the whole
 * id whenever it is copied (a press, or a selection and the copy key).
 * @param {ShortidProps} props
 * @returns {HTMLElement}
 */
export function Shortid({ id, length = SHORT, onCopy }) {
  const parts = [h('span', { class: 'z-shortid__head', text: id.slice(0, length) }), id.length > length ? h('span', { class: 'z-shortid__rest', text: id.slice(length) }) : null];
  const el = h(onCopy ? 'button' : 'span', { class: 'z-shortid', attrs: { title: id, type: onCopy ? 'button' : undefined } }, parts);
  // A selection that holds the id gives all of it, whatever the browser does with the clipped part.
  el.addEventListener('copy', (e) => {
    const sel = window.getSelection();
    if (!sel || sel.isCollapsed || !sel.containsNode(el, true)) return;
    e.preventDefault();
    /** @type {ClipboardEvent} */ (e).clipboardData?.setData('text/plain', id);
  });
  if (onCopy) el.addEventListener('click', () => onCopy(id));
  return el;
}
