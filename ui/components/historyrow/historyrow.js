import { h } from '../../lib/dom.js';
import { t } from '../../lib/i18n.js';

export const STATES = Object.freeze({ expired: 1, revoked: 1, ended: 1 });

/**
 * @param {{ state: keyof typeof STATES, title: string, sub: string }} props
 * @returns {HTMLDivElement}
 */
export function Historyrow({ state, title, sub }) {
  return h('div', { class: 'z-historyrow' }, [h('span', { class: 'z-historyrow__state', data: { state }, text: t(`historyrow.state.${state}`) }), h('span', { class: 'z-historyrow__title', data: { mono: true }, attrs: { title }, text: title }), h('span', { class: 'z-historyrow__sub', text: sub })]);
}
