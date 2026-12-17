import { frag } from '../lib/dom.js';
import { t } from '../lib/i18n.js';

const MARK = '\u0001';

/**
 * A message that holds elements, such as a number set in its own style. The translator sees one sentence with named
 * slots, so the word order of the language decides where the elements go.
 * @param {string} key
 * @param {Record<string, unknown>} params Plain values for the message.
 * @param {Record<string, Node | string>} nodes Elements for the slots of the same message.
 * @returns {DocumentFragment}
 */
export function richText(key, params, nodes) {
  const marked = Object.fromEntries(Object.keys(nodes).map((name) => [name, `${MARK}${name}${MARK}`]));
  const parts = t(key, { ...params, ...marked }).split(MARK);
  return frag(parts.map((part, i) => (i % 2 ? nodes[part] ?? '' : part)).filter((p) => p !== ''));
}
