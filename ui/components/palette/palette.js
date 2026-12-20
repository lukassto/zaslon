import { t } from '../../lib/i18n.js';
import { clock } from '../../lib/clock.js';
import { clear, h, toggleState } from '../../lib/dom.js';
import { Kbd } from '../kbd/index.js';

/**
 * @typedef {object} PaletteItem
 * @property {string} group
 * @property {string} label
 * @property {string} [hint]
 * @property {() => void} run
 */

/**
 * @typedef {object} PaletteProps
 * @property {(query: string) => readonly PaletteItem[]} search Ranking and grouping are the caller's job.
 * @property {(query: string) => Promise<readonly PaletteItem[]>} [searchMore] Items that need the server (decisions); they are added under the quick ones once they arrive, and only while the query is still the same.
 * @property {string} [placeholder]
 */

/** Server-side items wait for this many characters and for a short pause in typing. */
const MORE_MIN_QUERY = 2;
const MORE_DELAY_MS = 150;

class PaletteView {
  #search;
  #searchMore;
  /** @type {readonly PaletteItem[]} */ #extra = [];
  /** @type {unknown} */ #pending = null;
  #selected = 0;
  /** @type {readonly PaletteItem[]} */ #current = [];
  /** @type {HTMLButtonElement[]} */ #buttons = [];
  #input;
  #list = h('div', { class: 'z-palette__list', attrs: { role: 'listbox' } });
  el;

  /** @param {PaletteProps} props */
  constructor({ search, searchMore, placeholder = t('palette.placeholder') }) {
    this.#search = search;
    this.#searchMore = searchMore;
    this.#input = h('input', { class: 'z-palette__input', attrs: { placeholder, 'aria-label': t('palette.label'), autocomplete: 'off', spellcheck: 'false' } });
    const foot = h('div', { class: 'z-palette__foot' }, [
      h('span', {}, [Kbd('↑'), Kbd('↓'), t('palette.move')]),
      h('span', {}, [Kbd('Enter'), t('palette.run')]),
      h('span', {}, [Kbd('Esc'), t('palette.close')]),
    ]);
    this.el = h('dialog', { class: 'z-palette' }, h('div', {}, [this.#input, this.#list, foot]));
    this.#input.addEventListener('input', () => {
      this.#selected = 0;
      this.#extra = [];
      this.render();
      this.#more();
    });
    this.#input.addEventListener('keydown', (e) => this.#onKey(/** @type {KeyboardEvent} */ (e)));
    this.el.addEventListener('click', (e) => {
      if (e.target === this.el) this.close();
    });
  }

  /** @param {KeyboardEvent} e */
  #onKey(e) {
    const { key } = e;
    if (key === 'ArrowDown') this.#selected = Math.min(this.#current.length - 1, this.#selected + 1);
    else if (key === 'ArrowUp') this.#selected = Math.max(0, this.#selected - 1);
    else if (key === 'Enter') this.#run(this.#selected);
    else return;
    e.preventDefault();
    if (key !== 'Enter') this.#mark();
  }

  #mark() {
    this.#buttons.forEach((b, i) => toggleState(b, 'sel', i === this.#selected));
    this.#buttons[this.#selected]?.scrollIntoView?.({ block: 'nearest' });
  }

  /** @param {number} i */
  #run(i) {
    const item = this.#current[i];
    this.close();
    if (item) setTimeout(item.run, 0);
  }

  /**
   * @param {PaletteItem} item
   * @param {number} i
   */
  #row(item, i) {
    return h('button', { class: 'z-palette__item', attrs: { type: 'button', role: 'option' }, on: { mouseenter: () => { this.#selected = i; this.#mark(); }, click: () => this.#run(i) } }, [h('span', { text: item.label }), h('span', { class: 'z-palette__hint', text: item.hint ?? '' })]);
  }

  /** Asks for the items that need the server once typing pauses, and keeps them only if the query did not change meanwhile. */
  #more() {
    clock().clearTimeout(this.#pending);
    const query = this.#input.value.trim();
    if (!this.#searchMore || query.length < MORE_MIN_QUERY) return;
    this.#pending = clock().setTimeout(() => {
      void this.#searchMore?.(query).then((items) => {
        if (this.#input.value.trim() !== query || !this.el.open) return;
        this.#extra = items;
        this.render();
      }, () => {});
    }, MORE_DELAY_MS);
  }

  render() {
    clear(this.#list);
    this.#current = [...this.#search(this.#input.value.trim()), ...this.#extra];
    this.#selected = Math.min(this.#selected, Math.max(0, this.#current.length - 1));
    let last = '';
    this.#buttons = this.#current.map((item, i) => {
      if (item.group !== last) {
        last = item.group;
        this.#list.appendChild(h('div', { class: 'z-palette__group', text: item.group }));
      }
      const row = this.#row(item, i);
      this.#list.appendChild(row);
      return row;
    });
    if (!this.#current.length) this.#list.appendChild(h('div', { class: 'z-palette__group', text: t('palette.no_results') }));
    this.#mark();
  }

  /** @param {string} [prefill] */
  open(prefill = '') {
    if (this.el.open) return;
    this.#input.value = prefill;
    this.#selected = 0;
    this.#extra = [];
    this.render();
    this.el.showModal();
    this.#input.focus();
    this.#more();
  }

  close() {
    if (this.el.open) this.el.close();
  }
}

/**
 * Command palette: a modal dialog with a search field and a grouped list. Arrow keys move, Enter runs, Escape closes.
 * @param {PaletteProps} props
 * @returns {PaletteView}
 */
export function Palette(props) {
  return new PaletteView(props);
}
