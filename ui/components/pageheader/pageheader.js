import { h } from '../../lib/dom.js';

/**
 * @typedef {object} PageHeaderProps
 * @property {string} title Sentence case, one line.
 * @property {string} [sub] One line under the title: what the page is for, never an instruction.
 * @property {string | Node} [crumb] The parent page, when the page is a level below another: a text, or a link back to it.
 * @property {Node} [primary] The one primary action of the page (a `Button` with `variant: 'primary'`). It sits last.
 * @property {readonly Node[]} [secondary] At most three ghost or secondary actions, placed before the primary.
 * @property {Node} [menu] A `Menu` for the rest, placed before the primary.
 */

/**
 * The one header of a page: title, a one-line subtitle and an action row with room for a single primary action. It
 * has the same place and height on every page, so the title never jumps between pages.
 * @param {PageHeaderProps} props
 * @returns {HTMLElement}
 */
export function PageHeader({ title, sub, crumb, primary, secondary = [], menu }) {
  const actions = h('div', { class: 'z-pageheader__actions' }, [...secondary.slice(0, 3), menu, primary]);
  const heading = h('div', { class: 'z-pageheader__text' }, [
    crumb ? h('div', { class: 'z-pageheader__crumb' }, crumb) : null,
    h('h1', { class: 'z-pageheader__title', text: title }),
    sub ? h('p', { class: 'z-pageheader__sub', attrs: { title: sub }, text: sub }) : null,
  ]);
  return h('header', { class: 'z-pageheader' }, [heading, actions]);
}
