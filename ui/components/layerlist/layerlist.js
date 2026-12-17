import { t } from '../../lib/i18n.js';
import { h } from '../../lib/dom.js';

/**
 * @typedef {object} LayerHit
 * @property {string} id Rule id.
 * @property {Node} chip The rule's verdict.
 * @property {string} layer
 * @property {boolean} [wins] The rule that decided.
 */

/**
 * Every rule that matched a command, the winning one first.
 * @param {readonly LayerHit[]} hits
 * @returns {HTMLOListElement}
 */
export function Layerlist(hits) {
  return h('ol', { class: 'z-layerlist' }, hits.map((x) => h('li', { class: 'z-layerlist__item', data: { state: x.wins ? 'win' : undefined } }, [h('span', { data: { mono: true }, text: x.id }), x.chip, h('span', { class: 'z-layerlist__layer', text: x.wins ? t('layerlist.wins', { layer: x.layer }) : x.layer })])));
}
