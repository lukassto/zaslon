/** Filter state of the Activity page: which facet values are on, the chips for them and the query for the server. */
import { BY_LABELS, hostLabel } from '../lib/audit.js';
import { shortSession } from '../lib/format.js';

/** @typedef {Record<string, readonly string[]>} Selection Facet id to the selected values. */

/** The facets the server counts, in display order. The server owns the values; the page owns the words. */
export const FACETS = Object.freeze([
  { id: 'verdict', label: 'Verdict' },
  { id: 'decided_by', label: 'Decided by' },
  { id: 'agent', label: 'Agent' },
  { id: 'subagent', label: 'Subagent type' },
  { id: 'session', label: 'Session' },
  { id: 'tool', label: 'Tool' },
  { id: 'rule', label: 'Rule' },
  { id: 'confirmed_by', label: 'Confirmed via' },
]);

/** The groups that start open; the others start folded. */
export const OPEN_FACETS = Object.freeze(['verdict', 'decided_by']);

const CONFIRMED_LABELS = Object.freeze(/** @type {Record<string, string>} */ ({ ui: 'ui', cli: 'cli', none: 'no approval' }));

/**
 * @param {string} facet
 * @param {string} value The value as the server counts it.
 * @returns {string} The words for a facet value.
 */
export function valueLabel(facet, value) {
  switch (facet) {
    case 'decided_by': return BY_LABELS[/** @type {keyof typeof BY_LABELS} */ (value)] ?? value;
    case 'agent': return hostLabel(value) || value;
    case 'session': return shortSession(value);
    case 'confirmed_by': return CONFIRMED_LABELS[value] ?? value;
    default: return value;
  }
}

export const RANGES = Object.freeze([
  { value: 86400000, label: 'Last 24 h' },
  { value: 7 * 86400000, label: 'Last 7 days' },
  { value: 14 * 86400000, label: 'Last 14 days' },
]);
export const DEFAULT_RANGE_MS = RANGES[1].value;
export const PAGE_SIZE = 120;

/**
 * The server filters on one value per facet, so choosing another value replaces the first.
 * @param {Selection} selected
 * @param {string} facet
 * @param {string} value
 * @returns {Selection} A new selection with the value switched.
 */
export function toggle(selected, facet, value) {
  const out = { ...selected, [facet]: [value] };
  if (selected[facet]?.includes(value)) delete out[facet];
  return out;
}

/**
 * @param {Record<string, string>} params Route parameters; only facet ids count.
 * @returns {Selection}
 */
export function fromParams(params) {
  /** @type {Record<string, string[]>} */
  const out = {};
  for (const f of FACETS) if (params[f.id]) out[f.id] = [params[f.id]];
  return out;
}

/** @param {Selection} selected @returns {{ id: string, label: string }[]} */
export function chipsOf(selected) {
  return FACETS.flatMap((f) => (selected[f.id] ?? []).map((v) => ({ id: `${f.id}\u0000${v}`, label: `${f.label}: ${valueLabel(f.id, v)}` })));
}

/**
 * @param {{ selected: Selection, q: string, rangeMs: number }} state
 * @param {{ limit?: number, cursor?: string }} [page]
 * @returns {import('../api/types.js').AuditQuery}
 */
export function queryOf({ selected, q, rangeMs }, page = {}) {
  return { rangeMs, q: q || undefined, filters: selected, ...page };
}

/**
 * The rows as JSON lines, one object per decision, with the names of the audit log.
 * @param {readonly import('../api/types.js').Entry[]} rows
 * @returns {string}
 */
export function jsonLines(rows) {
  return `${rows.map((e) => JSON.stringify({ id: e.id, time: new Date(e.ts).toISOString(), session: e.session, tool: e.tool, rule: e.rule, verdict: e.deferred ? 'defer' : e.verdict, project: e.project, approval: e.approval })).join('\n')}\n`;
}

/**
 * Consecutive rows that say the same thing (same verdict, rule, command, session, decider and day) fold into one
 * with a count, so a repeated call reads as one event. The row stands for the newest of them.
 * @param {readonly import('../api/types.js').Entry[]} rows Newest first.
 * @param {(ts: number) => string} dayOf Names the day of a row; a run never crosses a day heading.
 * @returns {{ entry: import('../api/types.js').Entry, count: number, oldest: number }[]}
 */
export function collapseRuns(rows, dayOf) {
  /** @type {{ entry: import('../api/types.js').Entry, count: number, oldest: number }[]} */
  const out = [];
  /** @param {import('../api/types.js').Entry} e */
  const key = (e) => [e.verdict, e.rule, e.cmd, e.session, e.decidedBy ?? '', e.approval, e.tainted, e.deferred, dayOf(e.ts)].join('\u0000');
  for (const e of rows) {
    const last = out.at(-1);
    if (last && key(last.entry) === key(e)) {
      last.count += 1;
      last.oldest = e.ts;
    } else out.push({ entry: e, count: 1, oldest: e.ts });
  }
  return out;
}

const HOUR_MS = 3600000;
/** A chart holds at most this many bars, so a long range gets wider bars instead of a finer comb. */
const MAX_BARS = 48;

/**
 * The bars of the chart: the range cut into buckets of whole hours that end with the current hour, so the last bar is
 * the hour that is running. A bucket is as many hours as keep the chart under {@link MAX_BARS} bars (one hour for 24 h,
 * 4 for 7 days, 7 for 14 days). The server sends only the hours that have a call, so the empty ones are filled in.
 * @param {readonly { time: string, allow: number, ask: number, deny: number }[]} hours Hours with calls, oldest first.
 * @param {number} now
 * @param {number} rangeMs
 * @returns {{ bars: { allow: number, ask: number, deny: number }[], step: number }} `step` is the hours one bar covers.
 */
export function histogram(hours, now, rangeMs) {
  const step = Math.max(1, Math.ceil(rangeMs / HOUR_MS / MAX_BARS));
  const count = Math.ceil(rangeMs / HOUR_MS / step);
  const current = Math.floor(now / HOUR_MS);
  const bars = Array.from({ length: count }, () => ({ allow: 0, ask: 0, deny: 0 }));
  for (const h of hours) {
    const back = Math.floor((current - Math.floor(Date.parse(h.time) / HOUR_MS)) / step);
    if (back < 0 || back >= count) continue;
    const bar = bars[count - 1 - back];
    bar.allow += h.allow;
    bar.ask += h.ask;
    bar.deny += h.deny;
  }
  return { bars, step };
}

/**
 * @param {number} rangeMs
 * @param {number} step Hours per bar.
 * @returns {[string, string, string]} The axis text of the chart: how far back it reaches, what a bar is, and now.
 */
export function axisLabels(rangeMs, step) {
  const hours = rangeMs / HOUR_MS;
  const back = hours <= 24 ? `${hours} h ago` : `${hours / 24} days ago`;
  return [back, `asks and denies per ${step === 1 ? 'hour' : `${step} hours`}`, 'now'];
}
