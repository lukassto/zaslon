import { h } from '../../lib/dom.js';

const WORD = /[A-Za-z_][A-Za-z0-9_]*$/;

/**
 * @typedef {{ label: string, hint: string }} Candidate
 * Suggestion list under the caret. Tab accepts, arrows move, Escape closes.
 * @param {HTMLTextAreaElement} area
 * @param {(before: string) => readonly Candidate[]} complete
 * @param {() => void} changed Called after a suggestion was inserted.
 */
export function Popup(area, complete, changed) {
  const el = h('div', { class: 'z-editor__popup', attrs: { role: 'listbox' } });
  el.hidden = true;
  /** @type {readonly Candidate[]} */
  let cands = [];
  let sel = 0;
  const paint = () => {
    el.hidden = cands.length === 0;
    el.replaceChildren(...cands.map((c, i) => h('button', { class: 'z-editor__option', data: { state: i === sel ? 'sel' : undefined }, attrs: { type: 'button', role: 'option' }, on: { mousedown: (e) => { e.preventDefault(); accept(i); } } }, [h('span', { text: c.label }), h('span', { class: 'z-editor__hint', text: c.hint })])));
  };
  /** @param {number} i */
  function accept(i) {
    const c = cands[i];
    if (!c) return;
    const at = area.selectionStart;
    area.setRangeText(c.label, at - (WORD.exec(area.value.slice(0, at))?.[0].length ?? 0), area.selectionEnd, 'end');
    close();
    changed();
  }
  function close() {
    cands = [];
    paint();
  }
  return {
    el,
    close,
    open: () => cands.length > 0,
    suggest() {
      const before = area.value.slice(0, area.selectionStart);
      cands = WORD.test(before) ? complete(before) : [];
      sel = 0;
      paint();
    },
    /** @param {KeyboardEvent} e @returns {boolean} Whether the key was used. */
    key(e) {
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') sel = (sel + (e.key === 'ArrowDown' ? 1 : cands.length - 1)) % cands.length;
      else if (e.key === 'Tab') accept(sel);
      else if (e.key === 'Escape') close();
      else return false;
      e.preventDefault();
      paint();
      return true;
    },
  };
}
