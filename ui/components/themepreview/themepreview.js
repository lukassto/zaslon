import { t } from '../../lib/i18n.js';
import { h } from '../../lib/dom.js';
import { Button } from '../button/index.js';
import { Card } from '../card/index.js';
import { Chip } from '../chip/index.js';
import { Ring } from '../ring/index.js';

/**
 * @typedef {object} ThemepreviewProps
 * @property {Node} brand Logo and app name, live.
 * @property {string} footer Product line of the sidebar.
 * @property {readonly string[]} nav First entry is shown as current.
 * @property {string} cardTitle
 * @property {string} text
 * @property {readonly { time: string, verdict: import('../chip/chip.js').ChipProps['verdict'], rule: string, cmd: string }[]} rows Sample audit rows.
 * @property {string} counter Position in the stack, shown in the card header.
 * @property {{ createdAt: number, expiresAt: number }} ring
 */

/**
 * The dashboard in miniature, built from the real components, so it follows every colour change at once.
 * @param {ThemepreviewProps} props
 * @returns {HTMLDivElement}
 */
export function Themepreview({ brand, footer, nav, cardTitle, counter, text, rows, ring }) {
  const countdown = Ring(ring);
  const body = h('div', { class: 'z-themepreview__card' }, [
    h('p', { class: 'z-themepreview__text', text }),
    h('div', { class: 'z-themepreview__actions' }, [Button({ label: t('common.approve'), variant: 'primary' }), Button({ label: t('common.dismiss') }), Button({ label: t('common.later') }), countdown.el]),
  ]);
  return h('div', { class: 'z-themepreview', attrs: { 'aria-hidden': 'true' } }, [
    h('div', { class: 'z-themepreview__side' }, [
      h('div', { class: 'z-themepreview__brand' }, brand),
      nav.map((n, i) => h('div', { class: 'z-themepreview__nav', data: { state: i === 0 ? 'on' : undefined }, text: n })),
      h('div', { class: 'z-themepreview__foot', text: footer }),
    ]),
    h('div', { class: 'z-themepreview__main' }, [
      Card({ title: cardTitle, body, actions: h('span', { class: 'z-themepreview__counter', data: { num: true }, text: counter }) }),
      h('div', { class: 'z-themepreview__rows' }, rows.map((r) => h('div', { class: 'z-themepreview__row' }, [h('span', { class: 'z-themepreview__time', data: { num: true }, text: r.time }), Chip({ verdict: r.verdict }), h('span', { class: 'z-themepreview__rule', text: r.rule }), h('span', { class: 'z-themepreview__cmd', data: { mono: true }, text: r.cmd })]))),
    ]),
  ]);
}

