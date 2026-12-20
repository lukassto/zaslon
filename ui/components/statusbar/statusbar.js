import { t } from '../../lib/i18n.js';
import { clear, h, retrigger, toggleState } from '../../lib/dom.js';
import { Button } from '../button/index.js';
import { Kbd } from '../kbd/index.js';
import { LiveDot } from '../livedot/index.js';

/**
 * @typedef {object} StatusBarProps
 * @property {(want: boolean) => void} onWrite Called after a click on the write switch with the state it asks for. The caller confirms and then calls `setArmed`.
 * @property {() => void} onConsole
 * @property {() => void} [onGrace] Called when the person ends the remembered confirmation.
 */

/**
 * The thin footer of the frame. Left: the write switch, whether the feed is live, the hook latency and the last
 * event. Right: the keys of the current page and the console toggle. Nothing here filters or navigates.
 * @param {StatusBarProps} props
 */
export function StatusBar({ onWrite, onConsole, onGrace }) {
  let armed = false;
  const state = h('span', { class: 'z-statusbar__state', text: t('statusbar.read_only') });
  const hintword = h('span', { class: 'z-statusbar__hintword', text: t('statusbar.enable') });
  const write = h('button', { class: 'z-statusbar__write', attrs: { type: 'button', role: 'switch', 'aria-checked': 'false', title: t('statusbar.write_title') }, on: { click: () => onWrite(!armed) } }, [
    h('span', { class: 'z-statusbar__track' }, h('span', { class: 'z-statusbar__knob' })),
    state,
    hintword,
  ]);
  const grace = h('button', { class: 'z-statusbar__grace', attrs: { type: 'button' }, on: { click: () => onGrace?.() } });
  grace.hidden = true;
  const live = h('span', { class: 'z-statusbar__item' }, [LiveDot({ variant: 'live' }), t('statusbar.live')]);
  const hook = h('span', { class: 'z-statusbar__item', data: { num: true } });
  const last = h('span', { class: 'z-statusbar__item', data: { num: true } });
  const hints = h('div', { class: 'z-statusbar__hints' });
  const toggle = Button({ label: t('console.toggle'), variant: 'ghost', size: 'sm', kbd: 'c', onClick: onConsole });
  toggle.setAttribute('aria-pressed', 'false');
  toggle.setAttribute('title', t('console.toggle_title'));
  toggle.classList.add('z-statusbar__console');
  const el = h('footer', { class: 'z-statusbar', attrs: { 'aria-label': t('statusbar.label') } }, [write, grace, live, hook, last, hints, toggle]);
  return {
    el,
    toggle,
    /** @param {boolean} on */
    setArmed(on) {
      armed = on;
      write.setAttribute('aria-checked', String(on));
      state.textContent = on ? t('statusbar.changes_enabled') : t('statusbar.read_only');
      if (!on) hintword.textContent = t('statusbar.enable');
      toggleState(el, 'armed', on);
    },
    /** @param {string} text What to show next to the state while changes are on: the time until the idle stop. */
    setIdle(text) {
      hintword.textContent = armed ? text : t('statusbar.enable');
    },
    /** @param {string | null} text The remembered confirmation as a chip, or null when none is in force. @param {string} [title] */
    setGrace(text, title = '') {
      grace.hidden = !text;
      grace.textContent = text ?? '';
      grace.title = title;
    },
    nudge() {
      retrigger(write, 'nudge');
    },
    /** @param {string | null} text Hook latency, null while no sample exists. */
    setHook(text) {
      hook.textContent = text ?? '';
      hook.hidden = !text;
    },
    /** @param {string | null} text Age of the newest decision, null when none was seen. */
    setLast(text) {
      last.textContent = text ?? '';
      last.hidden = !text;
    },
    /** @param {readonly (readonly [string, string])[]} list Key and meaning of the current page; at most two show. */
    setHints(list) {
      clear(hints);
      for (const [key, label] of list) hints.appendChild(h('span', { class: 'z-statusbar__hint' }, [Kbd(key), label]));
    },
    /** @param {boolean} open */
    setConsoleOpen(open) {
      toggle.setAttribute('aria-pressed', String(open));
    },
  };
}
