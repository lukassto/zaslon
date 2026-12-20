import { h, toggleState } from '../../lib/dom.js';
import { Button } from '../button/index.js';

export const VARIANTS = Object.freeze({ default: 1, icon: 1, ghost: 1 });

/**
 * @typedef {object} MenuItem
 * @property {string} id
 * @property {string} label
 * @property {string} [hint] One line that says what the choice does.
 * @typedef {object} MenuProps
 * @property {string} label Text of the button that opens the menu.
 * @property {readonly MenuItem[]} items
 * @property {keyof typeof VARIANTS} [variant] `ghost` is a quiet text button for a header that already has a primary action. `icon` opens from a small ⋯ button, named by `label`, for a row that shows it on hover.
 * @property {(id: string) => void} onPick
 */

/**
 * A button that opens a short list of actions, each with a line of explanation. It closes after a pick, on Escape and
 * on a click outside. Use it for actions; a choice that filters belongs in a select.
 * @param {MenuProps} props
 * @returns {{ el: HTMLDivElement, setDisabled: (disabled: boolean) => void, close: () => void }}
 */
export function Menu({ label, items, onPick, variant = 'default' }) {
  const icon = variant === 'icon';
  const trigger = Button({ label: icon ? '⋯' : label, variant: variant === 'default' ? 'secondary' : 'ghost', size: 'sm', onClick: () => (open ? close() : show()) });
  if (icon) trigger.setAttribute('aria-label', label);
  trigger.setAttribute('aria-haspopup', 'menu');
  trigger.setAttribute('aria-expanded', 'false');
  trigger.setAttribute('data-menu', '');
  const buttons = items.map((it) => h('button', { class: 'z-menu__item', data: { id: it.id }, attrs: { type: 'button', role: 'menuitem' }, on: { click: () => { close(); onPick(it.id); } } }, [
    h('span', { class: 'z-menu__label', text: it.label }),
    it.hint ? h('span', { class: 'z-menu__hint', text: it.hint }) : null,
  ]));
  const list = h('div', { class: 'z-menu__list', attrs: { role: 'menu' } }, buttons);
  list.hidden = true;
  const el = h('div', { class: 'z-menu', data: { variant } }, [trigger, list]);
  let open = false;
  /** @param {Event} e */
  const outside = (e) => { if (!el.contains(/** @type {Node} */ (e.target))) close(); };
  /** @param {KeyboardEvent} e */
  const keys = (e) => {
    if (e.key === 'Escape') { close(); trigger.focus(); return; }
    const at = buttons.indexOf(/** @type {HTMLButtonElement} */ (document.activeElement));
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      buttons[(at + (e.key === 'ArrowDown' ? 1 : buttons.length - 1) + (at < 0 ? 1 : 0)) % buttons.length].focus();
    }
  };
  function show() {
    if (trigger.disabled) return;
    open = true;
    list.hidden = false;
    toggleState(el, 'open', true);
    // The list opens under the start of the button; where that would run past the window, it opens under the end instead.
    toggleState(el, 'end', false);
    toggleState(el, 'end', list.getBoundingClientRect().right > window.innerWidth);
    trigger.setAttribute('aria-expanded', 'true');
    document.addEventListener('click', outside, true);
    document.addEventListener('keydown', keys);
    buttons[0]?.focus();
  }
  function close() {
    if (!open) return;
    open = false;
    list.hidden = true;
    toggleState(el, 'open', false);
    trigger.setAttribute('aria-expanded', 'false');
    document.removeEventListener('click', outside, true);
    document.removeEventListener('keydown', keys);
  }
  return { el, setDisabled: (disabled) => { trigger.toggleAttribute('disabled', disabled); if (disabled) close(); }, close };
}
