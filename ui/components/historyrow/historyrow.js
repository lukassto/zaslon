import { h } from '../../lib/dom.js';

export const STATES = Object.freeze({ expired: 1, revoked: 1, ended: 1 });

/**
 * @param {{ state: keyof typeof STATES, title: string, sub: string }} props
 * @returns {HTMLDivElement}
 */
export function Historyrow({ state, title, sub }) {
  return h('div', { class: 'z-historyrow' }, [h('span', { class: 'z-historyrow__state', data: { state }, text: state }), h('span', { class: 'z-historyrow__title', data: { mono: true }, text: title }), h('span', { class: 'z-historyrow__sub', text: sub })]);
}
