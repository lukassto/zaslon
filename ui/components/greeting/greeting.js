import { h } from '../../lib/dom.js';
import { Link } from '../link/index.js';

/**
 * @typedef {object} GreetingProps
 * @property {string} text
 * @property {string} [note] Quiet sentence after the text.
 * @property {{ label: string, href: string }} [link]
 */

/**
 * The calm opening line of a page, with an optional quiet note and link.
 * @param {GreetingProps} props
 */
export function Greeting({ text, note, link }) {
  const main = h('span', { text });
  const el = h('p', { class: 'z-greeting' }, [main, note ? [' ', h('span', { class: 'z-greeting__note' }, [`${note} `, link ? Link({ label: link.label, href: link.href }) : null])] : null]);
  return {
    el,
    /** @param {string} next */
    setText(next) {
      main.textContent = next;
    },
  };
}
