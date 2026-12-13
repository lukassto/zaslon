import { h } from '../../lib/dom.js';
import { Spacer } from '../spacer/index.js';

export const VARIANTS = Object.freeze({ label: 1, section: 1 });

/**
 * `label` is a small uppercase label above a group of rows. `section` is the plain heading of a page section, with a
 * quiet hint after it and an action at the far end.
 * @param {{ text: string, variant?: keyof typeof VARIANTS, hint?: string, action?: Node }} props
 * @returns {HTMLElement}
 */
export function Heading({ text, variant = 'label', hint, action }) {
  if (variant === 'label') return h('h4', { class: 'z-heading', data: { variant }, text });
  return h('div', { class: 'z-heading', data: { variant } }, [h('h3', { class: 'z-heading__title', text }), hint ? h('span', { class: 'z-heading__hint', text: hint }) : null, action ? Spacer() : null, action ?? null]);
}
