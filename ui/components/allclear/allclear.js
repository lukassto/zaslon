import { h } from '../../lib/dom.js';
import { Icon } from '../icon/index.js';

/**
 * @typedef {object} AllclearProps
 * @property {string} title
 * @property {string} text
 * @property {string} [sub] Live detail line, empty by default.
 * @property {Node} [action]
 */

/**
 * @param {AllclearProps} props
 * @returns {{ el: HTMLDivElement, setSub: (text: string) => void }}
 */
export function Allclear({ title, text, sub = '', action }) {
  const subEl = h('p', { class: 'z-allclear__sub', text: sub });
  const el = h('div', { class: 'z-allclear' }, [
    h('div', { class: 'z-allclear__mark' }, Icon({ name: 'check' })),
    h('h3', { class: 'z-allclear__title', text: title }),
    h('p', { class: 'z-allclear__text', text }),
    subEl,
    action,
  ]);
  return { el, setSub: (value) => { subEl.textContent = value; } };
}
