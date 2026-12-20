import { h, toggleState } from '../../lib/dom.js';
import { t } from '../../lib/i18n.js';
import { Input } from '../input/index.js';
import { Menu } from '../menu/index.js';
import { Tag } from '../tag/index.js';

/**
 * @typedef {object} HostrowProps
 * @property {string} pattern The trusted pattern, shown in monospace.
 * @property {string} type Kind of pattern: IP, CIDR, host or wildcard.
 * @property {string} scope What it covers, in a few words.
 * @property {string} note The person's note, empty for none.
 * @property {string} added "Added" and the time, or nothing for an entry that was written by hand.
 * @property {string} [addedTitle] The absolute time, as a tooltip.
 * @property {string} used "Last used" and the time, or "Never used".
 * @property {boolean} [fresh] Highlights the row of an entry that was just added.
 * @property {(id: 'copy' | 'note' | 'remove') => void} onPick An action of the row menu. `note` is handled by the row itself and then reported.
 * @property {(note: string) => void} onNote The note was edited and should be saved.
 */

/**
 * One trusted host: the pattern, its kind and scope, the person's note, when it was added and last used, and a menu with
 * Copy pattern, Edit note and Remove. The note edits in place.
 * @param {HostrowProps} props
 */
export function Hostrow({ pattern, type, scope, note, added, addedTitle, used, fresh = false, onPick, onNote }) {
  const noteCell = h('div', { class: 'z-hostrow__note' });
  /** Shows the note as text, or the quiet "Add note" hint. */
  function showNote() {
    noteCell.replaceChildren(h('button', { class: 'z-hostrow__notebtn', data: { empty: !note }, attrs: { type: 'button', title: note ? t('hostrow.note.edit_title', { note }) : t('hostrow.note.add_title') }, text: note || t('hostrow.note.add'), on: { click: edit } }));
  }
  function edit() {
    const input = /** @type {HTMLInputElement} */ (Input({ label: t('hostrow.note.label', { pattern }), value: note, placeholder: t('hostrow.note.placeholder'), maxLength: 80, size: 'sm' }));
    let finished = false;
    /** @param {boolean} save */
    const end = (save) => {
      if (finished) return;
      finished = true;
      const next = input.value.trim();
      if (save && next !== note) onNote(next);
      else showNote();
    };
    input.addEventListener('keydown', (/** @type {KeyboardEvent} */ e) => {
      if (e.key === 'Enter') { e.preventDefault(); end(true); }
      if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); end(false); }
    });
    input.addEventListener('blur', () => end(true));
    noteCell.replaceChildren(input);
    input.focus();
    input.select();
  }
  const menu = Menu({ label: t('hostrow.more'), variant: 'icon', items: [
    { id: 'copy', label: t('hostrow.menu.copy') },
    { id: 'note', label: t('hostrow.menu.note') },
    { id: 'remove', label: t('hostrow.menu.remove') },
  ], onPick: (id) => (id === 'note' ? edit() : onPick(/** @type {'copy' | 'remove'} */ (id))) });
  showNote();
  const el = h('div', { class: 'z-hostrow', data: { state: fresh ? 'new' : undefined } }, [
    h('span', { class: 'z-hostrow__pattern', attrs: { title: pattern }, text: pattern }),
    Tag(type),
    h('span', { class: 'z-hostrow__scope', attrs: { title: scope }, text: scope }),
    noteCell,
    h('span', { class: 'z-hostrow__added', attrs: { title: addedTitle }, text: added }),
    h('span', { class: 'z-hostrow__used', text: used }),
    menu.el,
  ]);
  return { el, leave: () => toggleState(el, 'leaving', true), editNote: edit };
}

/**
 * The column names above the rows. It is built on the same grid as a row and hides the same columns, so the names stay
 * over their values at every width.
 * @returns {HTMLElement}
 */
export function HostrowHead() {
  return h('div', { class: 'z-hostrow', data: { state: 'head' } }, [
    h('span', { class: 'z-hostrow__pattern', text: t('hostrow.head.pattern') }),
    h('span', { class: 'z-hostrow__headtype', text: t('hostrow.head.type') }),
    h('span', { class: 'z-hostrow__scope', text: t('hostrow.head.scope') }),
    h('span', { class: 'z-hostrow__note', text: t('hostrow.head.note') }),
    h('span', { class: 'z-hostrow__added', text: t('hostrow.head.added') }),
    h('span', { class: 'z-hostrow__used', text: t('hostrow.head.used') }),
    h('span'),
  ]);
}
