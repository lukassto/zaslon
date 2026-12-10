import { h, hasState, toggleState } from '../../lib/dom.js';

/**
 * @typedef {object} SectionProps
 * @property {string} title
 * @property {string} [summary]
 * @property {Node} body
 * @property {boolean} [open]
 * @property {(open: boolean) => void} [onToggle]
 */

/**
 * Collapsible section. The body folds with a grid-row transition, so its height is never measured.
 * @param {SectionProps} props
 * @returns {{ el: HTMLElement, set: (open: boolean) => void, isOpen: () => boolean }}
 */
export function Section({ title, summary = '', body, open = false, onToggle }) {
  const head = h('button', { class: 'z-section__head', attrs: { type: 'button', 'aria-expanded': String(open) } }, [
    h('span', { class: 'z-section__chevron', attrs: { 'aria-hidden': 'true' } }),
    h('span', { class: 'z-section__title', text: title }),
    h('span', { class: 'z-section__summary', text: summary }),
  ]);
  const el = h('section', { class: 'z-section' }, [head, h('div', { class: 'z-section__collapse' }, h('div', { class: 'z-section__collapsein' }, h('div', { class: 'z-section__body' }, body)))]);
  /** @param {boolean} next */
  const set = (next) => {
    toggleState(el, 'open', next);
    head.setAttribute('aria-expanded', String(next));
  };
  head.addEventListener('click', () => {
    const next = !hasState(el, 'open');
    set(next);
    onToggle?.(next);
  });
  set(open);
  return { el, set, isOpen: () => hasState(el, 'open') };
}
