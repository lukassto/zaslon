import { clear, h, setLocal } from '../../lib/dom.js';
import { formatClock, formatDay, formatHm, shortSession } from '../../lib/format.js';
import { clock } from '../../lib/clock.js';
import { hostLabel, projectName } from '../../lib/audit.js';
import { t } from '../../lib/i18n.js';
import { Input } from '../input/index.js';
import { LiveDot } from '../livedot/index.js';
import { Tag } from '../tag/index.js';
import { Spacer } from '../spacer/index.js';

/** Axis marks: the start, three steps in between and the end. */
const AXIS_STEPS = 4;
/** Above this range the axis shows days, not times. */
const DAY_AXIS_FROM_MS = 2 * 86400000;
const PERCENT = 100;
const MIN_SPAN_PERCENT = 0.5;

/**
 * @typedef {object} LanesProps
 * @property {readonly { value: number, label: string }[]} ranges Range choices in milliseconds.
 * @property {number} range The selected range in milliseconds.
 * @property {(rangeMs: number) => void} onRange
 * @property {(sessionId: string) => void} onSelect A lane label was pressed.
 * @property {(entryId: string) => void} onTick A tick was pressed.
 */

/** @param {number} at @param {number} from @param {number} range */
const percent = (at, from, range) => `${((at - from) / range) * PERCENT}%`;

/**
 * @param {import('../../api/types.js').LaneSession} lane
 * @param {number} from
 * @param {number} range
 * @param {LanesProps} props
 */
function laneRow({ session, ticks, releases, taintAt }, from, range, props) {
  const track = h('div', { class: 'z-lanes__track' });
  if (taintAt != null) {
    // A dashed line, not a word on the track: the word sat on top of the ticks. The tag in the label names it.
    const flag = h('span', { class: 'z-lanes__taint', attrs: { title: t('lanes.taint_title') } });
    setLocal(flag, 'at', percent(Math.max(from, taintAt), from, range));
    track.appendChild(flag);
  }
  for (const r of releases) {
    const span = h('span', { class: 'z-lanes__release', attrs: { title: `${r.id} ${r.title}` } });
    setLocal(span, 'at', percent(r.from, from, range));
    setLocal(span, 'w', `${Math.max(MIN_SPAN_PERCENT, ((r.to - r.from) / range) * PERCENT)}%`);
    track.appendChild(span);
  }
  for (const k of ticks) {
    const tick = h('button', { class: 'z-lanes__tick', data: { verdict: k.verdict, state: [k.outcome === 'stopped' ? 'stopped' : '', k.sub && k.sub !== 'main' ? 'sub' : ''].filter(Boolean).join(' ') || undefined }, attrs: { type: 'button', title: `${formatClock(k.ts)} ${k.verdict} ${k.cmd}` }, on: { click: () => props.onTick(k.id) } });
    setLocal(tick, 'at', percent(k.ts, from, range));
    track.appendChild(tick);
  }
  return h('div', { class: 'z-lanes__lane' }, [labelOf(session, taintAt != null, props), track]);
}

/**
 * @param {import('../../api/types.js').Session} session
 * @param {boolean} tainted
 * @param {LanesProps} props
 */
function labelOf(session, tainted, props) {
  return h('button', { class: 'z-lanes__label', attrs: { type: 'button', title: [t('lanes.open', { id: session.id }), hostLabel(session.hosts[0]), session.projects[0]].filter(Boolean).join(' · ') }, on: { click: () => props.onSelect(session.id) } }, [
    // The folder tells two lanes of one agent apart; the agent name stays in the tooltip, and is the label when no folder is known.
    h('b', { data: { mono: true }, text: shortSession(session.id) }), h('span', { text: projectName(session.projects[0]) || hostLabel(session.hosts[0]) }), session.live ? LiveDot() : null, tainted ? Tag(t('lanes.taint'), { tone: 'warn' }) : null,
  ]);
}

/**
 * Session lanes: one row per session, one tick per call, hollow where an ask was stopped, a bar where a release ran.
 * @param {LanesProps} props
 */
export function Lanes(props) {
  const rows = h('div', { class: 'z-lanes__rows' });
  const select = Input({ kind: 'select', label: t('lanes.range'), options: props.ranges.map((r) => r.label), value: props.ranges.find((r) => r.value === props.range)?.label, onInput: (label) => props.onRange(props.ranges.find((r) => r.label === label)?.value ?? props.range) });
  const el = h('div', { class: 'z-lanes' }, [
    h('div', { class: 'z-lanes__head' }, [h('h3', { text: t('lanes.title') }), h('span', { class: 'z-lanes__hint', text: t('lanes.hint') }), Spacer(), select]),
    rows,
  ]);
  return {
    el,
    /** @param {readonly import('../../api/types.js').LaneSession[]} lanes @param {number} range */
    update(lanes, range) {
      const to = clock().now();
      const from = to - range;
      clear(rows);
      const axis = h('div', { class: 'z-lanes__lane z-lanes__axis' }, [h('div'), h('div', { class: 'z-lanes__track' }, Array.from({ length: AXIS_STEPS + 1 }, (_, i) => {
        const at = from + (range * i) / AXIS_STEPS;
        const mark = h('span', { class: 'z-lanes__mark', data: { num: true }, text: range > DAY_AXIS_FROM_MS ? formatDay(at, to) : formatHm(at) });
        setLocal(mark, 'at', `${(i / AXIS_STEPS) * PERCENT}%`);
        return mark;
      }))]);
      rows.append(axis, ...lanes.map((l) => laneRow(l, from, range, props)));
    },
  };
}
