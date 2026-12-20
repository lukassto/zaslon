import { t } from '../../lib/i18n.js';
import { h, toggleState } from '../../lib/dom.js';
import { formatCount } from '../../lib/format.js';
import { Chip } from '../chip/index.js';

/**
 * @param {import('./filterbar.js').FilterGroup} g
 * @param {string | undefined} value The chosen value of the group, if any.
 * @param {(value: string) => void} onPick
 * @returns {HTMLElement} The list of values that opens under a chip.
 */
function listOf(g, value, onPick) {
  const options = g.options.map((o) => h('button', { class: 'z-filterbar__option', data: { id: g.id, value: o.value, state: o.value === value ? 'on' : undefined }, attrs: { type: 'button', 'aria-pressed': String(o.value === value) }, on: { click: () => onPick(o.value) } }, [
    h('span', { class: 'z-filterbar__text' }, o.verdict ? Chip({ verdict: o.verdict, pip: true }) : o.label),
    h('span', { class: 'z-filterbar__num', data: { num: true }, text: formatCount(o.count) }),
  ]));
  const box = h('div', { class: 'z-filterbar__list' }, options.length ? options : h('span', { class: 'z-filterbar__empty', text: t('filterbar.none_recorded') }));
  // A list that would run past the window opens towards the other side, once it has a size.
  queueMicrotask(() => { if (typeof window !== 'undefined') toggleState(box, 'end', box.getBoundingClientRect().right > window.innerWidth); });
  return box;
}

/**
 * One filter chip and, while it is open, its list.
 * @param {import('./filterbar.js').FilterGroup} g
 * @param {{ value: string | undefined, open: boolean, onToggle: () => void, onPick: (value: string) => void }} on
 * @returns {HTMLElement}
 */
export function groupOf(g, { value, open, onToggle, onPick }) {
  const shown = value === undefined ? g.label : t('filterbar.chip', { facet: g.label, value: g.options.find((o) => o.value === value)?.label ?? value });
  const trigger = h('button', { class: 'z-filterbar__chip', data: { id: g.id, state: value === undefined ? undefined : 'on' }, attrs: { type: 'button', 'aria-haspopup': 'true', 'aria-expanded': String(open) }, on: { click: onToggle } }, [h('span', { class: 'z-filterbar__chiptext', text: shown }), h('span', { class: 'z-filterbar__caret', attrs: { 'aria-hidden': 'true' } })]);
  return h('div', { class: 'z-filterbar__group' }, [trigger, open ? listOf(g, value, onPick) : null]);
}
