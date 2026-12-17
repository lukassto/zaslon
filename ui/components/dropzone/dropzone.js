import { h, toggleState } from '../../lib/dom.js';

/**
 * @typedef {object} DropzoneProps
 * @property {string} title
 * @property {string} text Rules of the upload.
 * @property {Node} preview What the current file looks like.
 * @property {string} accept Accepted media types.
 * @property {readonly Node[]} [actions] Buttons under the note.
 * @property {(file: File) => void} onFile
 */

/**
 * A file drop target with a plain file input as the fallback.
 * @param {DropzoneProps} props
 */
export function Dropzone({ title, text, preview, accept, actions = [], onFile }) {
  const note = h('p', { class: 'z-dropzone__note' });
  const input = h('input', { class: 'z-dropzone__file', attrs: { type: 'file', accept, 'aria-label': title } });
  const el = h('div', { class: 'z-dropzone' }, [h('div', { class: 'z-dropzone__preview' }, preview), h('div', { class: 'z-dropzone__body' }, [h('b', { text: title }), h('p', { class: 'z-dropzone__text', text }), input, note, h('div', { class: 'z-dropzone__actions' }, actions)])]);
  input.addEventListener('change', () => input.files?.[0] && onFile(input.files[0]));
  for (const name of ['dragenter', 'dragover']) el.addEventListener(name, (e) => { e.preventDefault(); toggleState(el, 'over', true); });
  for (const name of ['dragleave', 'drop']) el.addEventListener(name, (e) => { e.preventDefault(); toggleState(el, 'over', false); });
  el.addEventListener('drop', (e) => {
    const file = /** @type {DragEvent} */ (e).dataTransfer?.files[0];
    if (file) onFile(file);
  });
  return { el, say: (/** @type {string} */ message) => { note.textContent = message; } };
}
