import { h } from '../../lib/dom.js';

/**
 * @typedef {object} NeedrowProps
 * @property {string} kicker What kind of thing waits, for example "Untrusted session".
 * @property {string} [meta] When it started, quietly after the kicker.
 * @property {string} title
 * @property {string} sub One line of facts under the title.
 * @property {readonly Node[]} actions Buttons: a ghost one for looking, a secondary one for acting. The row itself is never the primary of the page.
 */

/**
 * One thing that waits for a person, as a hairline row of the Needs you list: a dot and a kind, the title, the facts
 * in one line and the actions at the end.
 * @param {NeedrowProps} props
 * @returns {HTMLElement}
 */
export function Needrow({ kicker, meta, title, sub, actions }) {
  return h('div', { class: 'z-needrow' }, [
    h('div', { class: 'z-needrow__main' }, [
      h('div', { class: 'z-needrow__top' }, [h('span', { class: 'z-needrow__kick', text: kicker }), meta ? h('span', { class: 'z-needrow__meta', text: meta }) : null]),
      h('div', { class: 'z-needrow__title', attrs: { title }, text: title }),
      h('div', { class: 'z-needrow__sub', attrs: { title: sub }, text: sub }),
    ]),
    h('div', { class: 'z-needrow__actions' }, actions),
  ]);
}
