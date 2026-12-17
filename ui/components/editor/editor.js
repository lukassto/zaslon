import { h, toggleState } from '../../lib/dom.js';
import { Popup } from './popup.js';

export const KINDS = Object.freeze({ yaml: 1, sql: 1 });
/** Token tones the page's tokenizer may return; each has a colour in the stylesheet. */
export const TOKENS = Object.freeze({ kw: 1, str: 1, num: 1, table: 1, col: 1, fn: 1 });

/**
 * @typedef {{ text: string, tone?: keyof typeof TOKENS }} Token
 * @typedef {object} EditorProps
 * @property {keyof typeof KINDS} [kind] `yaml` shows line numbers, `sql` shows coloured tokens.
 * @property {string} label Accessible name.
 * @property {string} [value]
 * @property {number} [rows]
 * @property {(text: string) => void} [onInput]
 * @property {() => void} [onRun] Called for Cmd or Ctrl plus Enter.
 * @property {(text: string) => readonly Token[]} [tokenize] Colours for `sql`.
 * @property {(before: string) => readonly { label: string, hint: string }[]} [complete] Suggestions for the word before the caret.
 */

/**
 * Plain text editor on a textarea. The coloured layer sits under a transparent textarea, so selection and caret stay native.
 * @param {EditorProps} props
 */
export function Editor({ kind = 'yaml', label, value = '', rows = 7, onInput, onRun, tokenize, complete }) {
  const area = h('textarea', { class: 'z-editor__text', attrs: { 'aria-label': label, spellcheck: 'false', wrap: 'off', rows } });
  area.value = value;
  const gutter = h('div', { class: 'z-editor__gutter', attrs: { 'aria-hidden': 'true' } });
  const overlay = h('pre', { class: 'z-editor__overlay', attrs: { 'aria-hidden': 'true' } });
  const popup = Popup(area, complete ?? (() => []), () => { paint(); onInput?.(area.value); });
  /** @type {Set<number>} */
  let errors = new Set();

  const paintGutter = () => {
    const n = area.value.split('\n').length;
    gutter.replaceChildren(...Array.from({ length: n }, (_, i) => h('div', { class: 'z-editor__line', data: { state: errors.has(i + 1) ? 'err' : undefined }, text: String(i + 1) })));
    syncScroll();
  };
  const syncScroll = () => {
    gutter.scrollTop = overlay.scrollTop = area.scrollTop;
    overlay.scrollLeft = area.scrollLeft;
  };
  const paintOverlay = () => {
    overlay.replaceChildren(...(tokenize?.(area.value) ?? [{ text: area.value }]).map((t) => (t.tone ? h('span', { data: { state: t.tone }, text: t.text }) : t.text)), '\n');
    syncScroll();
  };
  const paint = () => (kind === 'yaml' ? paintGutter() : paintOverlay());

  area.addEventListener('input', () => {
    paint();
    if (kind === 'sql') popup.suggest();
    onInput?.(area.value);
  });
  area.addEventListener('scroll', syncScroll);
  area.addEventListener('blur', () => popup.close());
  area.addEventListener('keydown', (e) => {
    if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
      e.preventDefault();
      onRun?.();
    } else if (popup.open()) popup.key(e);
  });

  const el = h('div', { class: 'z-editor', data: { kind } }, [kind === 'yaml' ? gutter : overlay, area, popup.el]);
  paint();
  return {
    el,
    area,
    value: () => area.value,
    /** @param {string} text */
    set(text) {
      area.value = text;
      paint();
    },
    /** @param {Iterable<number>} lines One based line numbers to flag. */
    setErrors(lines) {
      errors = new Set(lines);
      toggleState(el, 'invalid', errors.size > 0);
      paint();
    },
    focus: () => area.focus(),
    /** @param {string} text Replaces the selection. */
    insert(text) {
      area.setRangeText(text, area.selectionStart, area.selectionEnd, 'end');
      area.focus();
      paint();
      onInput?.(area.value);
    },
  };
}
