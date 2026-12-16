import { t } from '../../lib/i18n.js';
import { clear, h, toggleState } from '../../lib/dom.js';
import { formatAgo, homePath } from '../../lib/format.js';
import { clock } from '../../lib/clock.js';
import { hostLabel } from '../../lib/audit.js';
import { shortSession } from '../../lib/format.js';
import { LiveDot } from '../livedot/index.js';

/**
 * @typedef {object} SessionListProps
 * @property {(sessionId: string) => void} onSelect
 */

/**
 * @param {import('../../api/types.js').Session} s
 * @param {boolean} on
 * @param {SessionListProps} props
 */
function item(s, on, props) {
  const { calls, asks, denies } = s.stats;
  const btn = h('button', { class: 'z-sessionlist__item', data: { id: s.id }, attrs: { type: 'button', 'aria-pressed': String(on) }, on: { click: () => props.onSelect(s.id) } }, [
    h('span', { class: 'z-sessionlist__top' }, [
      LiveDot({ variant: s.live ? 'live' : 'off' }),
      h('b', { data: { mono: true }, attrs: { title: s.id }, text: `s-${shortSession(s.id)}` }),
      h('span', { class: 'z-sessionlist__agent', text: hostLabel(s.hosts[0]) }),
      s.tainted ? h('span', { class: 'z-sessionlist__badge', text: t('sessionlist.tainted') }) : null,
    ]),
    h('span', { class: 'z-sessionlist__cwd', data: { mono: true }, text: homePath(s.projects[0] ?? '') }),
    h('span', { class: 'z-sessionlist__stats', data: { num: true }, text: t('sessionlist.stats', { calls, asks, denies, ago: formatAgo(s.first, clock().now()) }) }),
  ]);
  toggleState(btn, 'on', on);
  return btn;
}

/**
 * A pick list of sessions with their counters.
 * @param {SessionListProps} props
 */
export function SessionList(props) {
  const el = h('div', { class: 'z-sessionlist' });
  return {
    el,
    /** @param {readonly import('../../api/types.js').Session[]} sessions @param {string | null} selected */
    update(sessions, selected) {
      clear(el);
      for (const s of sessions) el.appendChild(item(s, s.id === selected, props));
    },
    /** @param {string | null} selected */
    select(selected) {
      for (const b of el.querySelectorAll('button')) {
        toggleState(b, 'on', b.dataset.id === selected);
        b.setAttribute('aria-pressed', String(b.dataset.id === selected));
      }
    },
  };
}
