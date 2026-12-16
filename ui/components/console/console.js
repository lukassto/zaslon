import { t } from '../../lib/i18n.js';
import { clear, h, setLocal } from '../../lib/dom.js';
import { Icon } from '../icon/index.js';
import { IconButton } from '../iconbutton/index.js';
import { Kbd } from '../kbd/index.js';
import { Link } from '../link/index.js';
import { Spacer } from '../spacer/index.js';
import { Text } from '../text/index.js';

export const DOCKS = Object.freeze({ split: 1, drawer: 1 });
export const TONES = Object.freeze({ dim: 1, ok: 1, err: 1, warn: 1, info: 1 });

/**
 * @typedef {object} ConsoleToggleProps
 * @property {(e: MouseEvent) => void} onClick
 */

/**
 * The header button that opens and closes the console.
 * @param {ConsoleToggleProps} props
 * @returns {HTMLButtonElement}
 */
export function ConsoleToggle({ onClick }) {
  return h('button', { class: 'z-button z-console__toggle', data: { variant: 'default', size: 'sm' }, attrs: { type: 'button', 'aria-pressed': 'false', title: t('console.toggle_title') }, on: { click: /** @type {EventListener} */ (onClick) } }, [Icon({ name: 'command' }), t('console.toggle'), Kbd('c')]);
}

/**
 * @typedef {object} ConsoleProps
 * @property {(command: string) => void} onCommand
 * @property {(state: { open: boolean, dock: keyof typeof DOCKS }) => void} [onState]
 * @property {string} [placeholder]
 */

/**
 * A session lane: ticks on a track, `me` marks the subject.
 * @param {{ label: string, ticks: readonly { at: number, verdict: string, me?: boolean }[], axis: readonly string[] }} lane
 * @returns {HTMLElement}
 */
function laneNode({ label, ticks, axis }) {
  const track = h('div', { class: 'z-console__lanetrack' }, ticks.map((tk) => {
    const tick = h('i', { class: 'z-console__tick', data: { verdict: tk.verdict, state: tk.me ? 'me' : undefined } });
    setLocal(tick, 'at', `${tk.at}%`);
    return tick;
  }));
  return h('div', {}, [h('div', { class: 'z-console__lanelabel', text: label }), track, h('div', { class: 'z-console__laneaxis' }, axis.map((a) => h('span', { text: a })))]);
}

class ConsolePane {
  #title = Text({ text: t('console.no_subject'), tone: 'dim' });
  #log = h('div', { class: 'z-console__log', attrs: { 'aria-live': 'polite' } });
  #dockLink;
  #props;
  /** @type {keyof typeof DOCKS} */ #dock = 'split';
  #isOpen = false;
  body = h('div', { class: 'z-console__body' });
  input;
  el;

  /** @param {ConsoleProps} props */
  constructor(props) {
    this.#props = props;
    this.input = h('input', { attrs: { id: 'console-input', spellcheck: 'false', placeholder: props.placeholder, autocomplete: 'off' } });
    const form = h('form', { class: 'z-console__form', attrs: { autocomplete: 'off' } }, [h('label', { attrs: { for: 'console-input' }, text: t('console.prompt') }), this.input]);
    this.#dockLink = Link({ label: t('console.dock', { mode: t('console.dock_mode.split') }), variant: 'quiet', onClick: () => this.setDock(this.#dock === 'split' ? 'drawer' : 'split') });
    this.el = h('aside', { class: 'z-console', attrs: { 'aria-hidden': 'true', 'aria-label': t('console.label') } }, [
      h('div', { class: 'z-console__top' }, [h('b', { text: t('console.top_title') }), this.#title, Spacer(), this.#dockLink, IconButton({ label: t('console.close'), onClick: () => this.close() })]),
      this.body,
      this.#log,
      form,
    ]);
    form.addEventListener('submit', (e) => {
      e.preventDefault();
      const text = this.input.value.trim();
      this.input.value = '';
      if (text) props.onCommand(text);
    });
    this.el.addEventListener('keydown', (e) => {
      if (/** @type {KeyboardEvent} */ (e).key === 'Escape') this.close();
    });
  }

  #emit() {
    this.#props.onState?.({ open: this.#isOpen, dock: this.#dock });
  }

  isOpen() {
    return this.#isOpen;
  }

  dock() {
    return this.#dock;
  }

  /** @param {string} text */
  setTitle(text) {
    this.#title.textContent = text;
  }

  open() {
    this.#isOpen = true;
    this.el.setAttribute('aria-hidden', 'false');
    this.#emit();
  }

  close() {
    this.#isOpen = false;
    this.el.setAttribute('aria-hidden', 'true');
    this.#emit();
  }

  /** @param {keyof typeof DOCKS} next */
  setDock(next) {
    this.#dock = next;
    this.#dockLink.textContent = t('console.dock', { mode: t(`console.dock_mode.${next}`) });
    this.#emit();
  }

  /**
   * @param {string} text
   * @param {keyof typeof TONES} [tone]
   */
  print(text, tone = 'info') {
    this.#log.appendChild(h('div', { class: 'z-console__out', data: { state: tone }, text }));
    this.#log.scrollTop = this.#log.scrollHeight;
  }

  clearLog() {
    clear(this.#log);
  }

  /**
   * @param {string} heading
   * @param {Node} node
   * @returns {HTMLElement}
   */
  section(heading, node) {
    const sec = h('section', { class: 'z-console__section' }, [h('div', { class: 'z-console__heading', text: heading }), node]);
    this.body.appendChild(sec);
    return sec;
  }

  /**
   * Placeholder shown when no subject is selected.
   * @param {string} text
   */
  empty(text) {
    clear(this.body);
    this.body.appendChild(h('div', { class: 'z-console__empty', text }));
  }

  /** @param {Parameters<typeof laneNode>[0]} lane */
  lane(lane) {
    return laneNode(lane);
  }
}

/**
 * Detail pane that docks next to the page (split) or over it (drawer). The shell geometry never changes.
 * @param {ConsoleProps} props
 * @returns {ConsolePane}
 */
export function Console(props) {
  return new ConsolePane(props);
}
