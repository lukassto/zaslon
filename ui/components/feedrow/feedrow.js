import { h } from '../../lib/dom.js';
import { Chip } from '../chip/index.js';

/**
 * @typedef {object} FeedrowProps
 * @property {string} id Audit entry id, so an opened row can be found again.
 * @property {string} time Display time.
 * @property {import('../chip/chip.js').ChipProps} chip
 * @property {string} rule
 * @property {string} cmd Command text, shown as text only.
 * @property {string} by
 * @property {string} session
 * @property {boolean} [tainted]
 * @property {boolean} [selected]
 * @property {(e: MouseEvent) => void} [onClick]
 */

/**
 * One audit row: time, verdict, rule, command, decided by, session.
 * @param {FeedrowProps} props
 * @returns {HTMLButtonElement}
 */
export function Feedrow({ id, time, chip, rule, cmd, by, session, tainted = false, selected = false, onClick }) {
  const states = [tainted ? 'tainted' : '', selected ? 'sel' : ''].filter(Boolean).join(' ');
  return h('button', { class: 'z-feedrow', data: { id, state: states || undefined }, attrs: { type: 'button' }, on: onClick ? { click: /** @type {EventListener} */ (onClick) } : {} }, [
    h('span', { class: 'z-feedrow__time', data: { num: true }, text: time }),
    Chip(chip),
    h('span', { class: 'z-feedrow__rule', text: rule }),
    h('span', { class: 'z-feedrow__cmd', data: { mono: true }, text: cmd }),
    h('span', { class: 'z-feedrow__by', text: by }),
    h('span', { class: 'z-feedrow__session', data: { mono: true }, text: session }),
  ]);
}
