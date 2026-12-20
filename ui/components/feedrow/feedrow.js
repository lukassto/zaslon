import { t } from '../../lib/i18n.js';
import { h } from '../../lib/dom.js';
import { Chip } from '../chip/index.js';
import { Tag } from '../tag/index.js';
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
 * @property {boolean} [pip] The verdict as a dot and a word, and a taint as a small tag after the session instead of a letter. For the long audit list.
 * @property {{ count: number, since: string }} [repeat] The row stands for `count` identical decisions, the oldest at `since`.
 * @property {boolean} [selected]
 * @property {{ label: string, onClick: () => void }} [action] A second action on the row, shown on hover and focus over the end of the row so that nothing moves. The row then sits in a wrapper.
 * @property {(e: MouseEvent) => void} [onClick]
 */

/** @param {{ tainted: boolean, pip: boolean, selected: boolean }} o @returns {string} The row's state words; the pip form shows a taint as a tag, not as the letter that the state draws. */
const stateOf = ({ tainted, pip, selected }) => [tainted && !pip ? 'tainted' : '', selected ? 'sel' : ''].filter(Boolean).join(' ');

/**
 * @param {string} cmd
 * @param {FeedrowProps['repeat']} repeat
 */
function cmdCell(cmd, repeat) {
  if (!repeat) return h('span', { class: 'z-feedrow__cmd', data: { mono: true }, attrs: { title: cmd }, text: cmd });
  return h('span', { class: 'z-feedrow__cmd', data: { mono: true } }, [h('span', { class: 'z-feedrow__cmdtext', attrs: { title: cmd }, text: cmd }), h('span', { class: 'z-feedrow__count', attrs: { title: t('feedrow.repeat_title', { count: repeat.count, since: repeat.since }) }, text: `x${repeat.count}` })]);
}

/**
 * @param {string} session
 * @param {boolean} tag A taint tag follows the id (the pip form); the letter form is drawn by CSS.
 */
function sessionCell(session, tag) {
  if (!tag) return h('span', { class: 'z-feedrow__session', data: { mono: true }, attrs: { title: session }, text: session });
  return h('span', { class: 'z-feedrow__session', attrs: { title: session } }, [h('span', { data: { mono: true }, text: session }), Tag(t('feedrow.tainted'), { tone: 'warn' })]);
}

/**
 * One audit row: time, verdict, rule, command, decided by, session.
 * @param {FeedrowProps} props
 * @returns {HTMLElement} The row button, or its wrapper when the row has an action.
 */
export function Feedrow({ id, time, chip, rule, cmd, by, session, tainted = false, pip = false, selected = false, repeat, action, onClick }) {
  const states = stateOf({ tainted, pip, selected });
  const row = h('button', { class: 'z-feedrow', data: { id, state: states || undefined }, attrs: { type: 'button' }, on: onClick ? { click: /** @type {EventListener} */ (onClick) } : {} }, [
    h('span', { class: 'z-feedrow__time', data: { num: true }, text: time }),
    Chip({ ...chip, pip }),
    h('span', { class: 'z-feedrow__rule', attrs: { title: rule }, text: rule }),
    cmdCell(cmd, repeat),
    h('span', { class: 'z-feedrow__by', attrs: { title: by }, text: by }),
    sessionCell(session, pip && tainted),
  ]);
  if (!action) return row;
  const button = IconButton({ label: action.label, icon: 'rules', onClick: (e) => { e.stopPropagation(); action.onClick(); } });
  button.classList.add('z-feedrow__action');
  button.title = action.label;
  return h('div', { class: 'z-feedrow__wrap' }, [row, button]);
}
