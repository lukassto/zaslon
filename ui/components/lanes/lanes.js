import { clear, h, setLocal } from '../../lib/dom.js';
import { formatClock, formatDay, formatHm, shortSession } from '../../lib/format.js';
import { clock } from '../../lib/clock.js';
import { hostLabel } from '../../lib/audit.js';
import { Input } from '../input/index.js';
import { LiveDot } from '../livedot/index.js';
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
    const flag = h('span', { class: 'z-lanes__taint', attrs: { title: 'Taint started here' }, text: 'taint' });
    setLocal(flag, 'at', percent(Math.max(from, taintAt), from, range));
    track.appendChild(flag);
  }
  for (const r of releases) {
    const span = h('span', { class: 'z-lanes__release', attrs: { title: `${r.id} ${r.title}` } });
    setLocal(span, 'at', percent(r.from, from, range));
    setLocal(span, 'w', `${Math.max(MIN_SPAN_PERCENT, ((r.to - r.from) / range) * PERCENT)}%`);
    track.appendChild(span);
  }
  for (const t of ticks) {
    const tick = h('button', { class: 'z-lanes__tick', data: { verdict: t.verdict, state: [t.outcome === 'stopped' ? 'stopped' : '', t.sub && t.sub !== 'main' ? 'sub' : ''].filter(Boolean).join(' ') || undefined }, attrs: { type: 'button', title: `${formatClock(t.ts)} ${t.verdict} ${t.cmd}` }, on: { click: () => props.onTick(t.id) } });
    setLocal(tick, 'at', percent(t.ts, from, range));
    track.appendChild(tick);
  }
  const label = h('button', { class: 'z-lanes__label', attrs: { type: 'button', title: `Open ${session.id}` }, on: { click: () => props.onSelect(session.id) } }, [
    h('b', { data: { mono: true }, text: shortSession(session.id) }), h('span', { text: hostLabel(session.hosts[0]) }), session.live ? LiveDot() : null,
  ]);
  return h('div', { class: 'z-lanes__lane' }, [label, track]);
}

/**
 * Session lanes: one row per session, one tick per call, hollow where an ask was stopped, a bar where a release ran.
 * @param {LanesProps} props
 */
export function Lanes(props) {
  const rows = h('div', { class: 'z-lanes__rows' });
  const select = Input({ kind: 'select', label: 'Lane range', options: props.ranges.map((r) => r.label), value: props.ranges.find((r) => r.value === props.range)?.label, onInput: (label) => props.onRange(props.ranges.find((r) => r.label === label)?.value ?? props.range) });
  const el = h('div', { class: 'z-lanes' }, [
    h('div', { class: 'z-lanes__head' }, [h('h3', { text: 'Session lanes' }), h('span', { class: 'z-lanes__hint', text: 'tick = call, colour = verdict, hollow = ask that was stopped' }), Spacer(), select]),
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
        const t = from + (range * i) / AXIS_STEPS;
        const mark = h('span', { class: 'z-lanes__mark', data: { num: true }, text: range > DAY_AXIS_FROM_MS ? formatDay(t, to) : formatHm(t) });
        setLocal(mark, 'at', `${(i / AXIS_STEPS) * PERCENT}%`);
        return mark;
      }))]);
      rows.append(axis, ...lanes.map((l) => laneRow(l, from, range, props)));
    },
  };
}
