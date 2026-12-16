import { t } from '../../lib/i18n.js';
import { h, retrigger, toggleState } from '../../lib/dom.js';
import { Switch } from '../switch/index.js';

/**
 * @typedef {object} ArmbarProps
 * @property {(armed: boolean) => void} onToggle Called after a click on the switch with the requested state.
 */

/**
 * Read-only by default. The switch only requests; the caller confirms and then calls `setArmed`.
 * @param {ArmbarProps} props
 */
export function Armbar({ onToggle }) {
  const sw = Switch({ label: t('armbar.enable_changes'), onChange: (next) => {
    sw.set(!next);
    onToggle(next);
  } });
  const state = h('span', { class: 'z-armbar__state', text: t('armbar.read_only') });
  const idle = h('span', { class: 'z-armbar__idle', data: { num: true } });
  const el = h('div', { class: 'z-armbar' }, [
    h('span', { class: 'z-armbar__lock', attrs: { 'aria-hidden': 'true' } }),
    state,
    h('span', { class: 'z-armbar__label' }, [sw.el, h('span', { text: t('armbar.enable_changes') })]),
    idle,
  ]);
  // The whole pill is the target: a click anywhere outside the switch itself presses the switch.
  el.addEventListener('click', (e) => {
    if (!(e.target instanceof Node) || !sw.el.contains(e.target)) sw.el.click();
  });
  return {
    el,
    /** @param {boolean} armed */
    setArmed(armed) {
      sw.set(armed);
      state.textContent = armed ? t('armbar.changes_enabled') : t('armbar.read_only');
      toggleState(el, 'armed', armed);
    },
    /** @param {string} text */
    setIdle(text) {
      idle.textContent = text;
    },
    nudge() {
      retrigger(el, 'nudge');
    },
  };
}
