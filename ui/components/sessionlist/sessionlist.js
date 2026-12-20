import { t } from '../../lib/i18n.js';
import { clear, h } from '../../lib/dom.js';
import { formatAgo, homePath, shortSession } from '../../lib/format.js';
import { clock } from '../../lib/clock.js';
import { hostLabel } from '../../lib/audit.js';
import { LiveDot } from '../livedot/index.js';
import { Tag } from '../tag/index.js';

/**
 * @typedef {object} SessionListProps
 * @property {(sessionId: string) => void} onSelect
 */

/**
 * @param {import('../../api/types.js').Session} s
 * @param {SessionListProps} props
 */
function item(s, props) {
  const { calls, asks, denies } = s.stats;
  return h('button', { class: 'z-sessionlist__item', data: { id: s.id }, attrs: { type: 'button' }, on: { click: () => props.onSelect(s.id) } }, [
    h('b', { class: 'z-sessionlist__id', data: { mono: true }, attrs: { title: s.id }, text: `s-${shortSession(s.id)}` }),
    h('span', { class: 'z-sessionlist__main' }, [
      h('span', { class: 'z-sessionlist__title' }, [
        hostLabel(s.hosts[0]),
        h('span', { class: 'z-sessionlist__cwd', data: { mono: true }, text: homePath(s.projects[0] ?? '') }),
        // The tag follows the name directly, so it never floats in a column of its own.
        s.tainted ? Tag(t('sessionlist.tainted'), { tone: 'warn' }) : null,
      ]),
      h('span', { class: 'z-sessionlist__stats', data: { num: true }, text: t('sessionlist.stats', { calls, asks, denies }) }),
    ]),
    h('span', { class: 'z-sessionlist__state' }, [LiveDot({ variant: s.live ? 'live' : 'off' }), s.live ? t('sessions.live') : formatAgo(s.last, clock().now())]),
  ]);
}

/**
 * Hairline rows of sessions with their counters; a row opens the session.
 * @param {SessionListProps} props
 */
export function SessionList(props) {
  const el = h('div', { class: 'z-sessionlist' });
  return {
    el,
    /** @param {readonly import('../../api/types.js').Session[]} sessions */
    update(sessions) {
      clear(el);
      for (const s of sessions) el.appendChild(item(s, props));
    },
  };
}
