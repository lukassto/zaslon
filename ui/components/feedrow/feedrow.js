import { t } from '../../lib/i18n.js';
import { h } from '../../lib/dom.js';
import { Chip } from '../chip/index.js';
import { IconButton } from '../iconbutton/index.js';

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
 * @property {{ count: number, since: string }} [repeat] The row stands for `count` identical decisions, the oldest at `since`.
 * @property {boolean} [selected]
 * @property {{ label: string, onClick: () => void }} [action] A second action on the row, shown on hover and focus over the end of the row so that nothing moves. The row then sits in a wrapper.
 * @property {(e: MouseEvent) => void} [onClick]
 */

/**
 * One audit row: time, verdict, rule, command, decided by, session.
 * @param {FeedrowProps} props
 * @returns {HTMLElement} The row button, or its wrapper when the row has an action.
 */
export function Feedrow({ id, time, chip, rule, cmd, by, session, tainted = false, selected = false, repeat, action, onClick }) {
  const states = [tainted ? 'tainted' : '', selected ? 'sel' : ''].filter(Boolean).join(' ');
  const row = h('button', { class: 'z-feedrow', data: { id, state: states || undefined }, attrs: { type: 'button' }, on: onClick ? { click: /** @type {EventListener} */ (onClick) } : {} }, [
    h('span', { class: 'z-feedrow__time', data: { num: true }, text: time }),
    Chip(chip),
    h('span', { class: 'z-feedrow__rule', attrs: { title: rule }, text: rule }),
    repeat
      ? h('span', { class: 'z-feedrow__cmd', data: { mono: true } }, [h('span', { class: 'z-feedrow__cmdtext', attrs: { title: cmd }, text: cmd }), h('span', { class: 'z-feedrow__count', attrs: { title: t('feedrow.repeat_title', { count: repeat.count, since: repeat.since }) }, text: `x${repeat.count}` })])
      : h('span', { class: 'z-feedrow__cmd', data: { mono: true }, attrs: { title: cmd }, text: cmd }),
    h('span', { class: 'z-feedrow__by', attrs: { title: by }, text: by }),
    h('span', { class: 'z-feedrow__session', data: { mono: true }, attrs: { title: session }, text: session }),
  ]);
  if (!action) return row;
  const button = IconButton({ label: action.label, icon: 'rules', onClick: (e) => { e.stopPropagation(); action.onClick(); } });
  button.classList.add('z-feedrow__action');
  button.title = action.label;
  return h('div', { class: 'z-feedrow__wrap' }, [row, button]);
}
