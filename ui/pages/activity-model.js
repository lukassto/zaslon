/** Filter state of the Activity page: which facet values are on, the chips for them and the query for the server. */
import { BY_LABELS } from '../lib/audit.js';

/** @typedef {Record<string, readonly string[]>} Selection Facet id to the selected values. */

/** The facets the server counts, in display order. The server owns the values; the page owns the words. */
export const FACETS = Object.freeze([
  { id: 'verdict', label: 'Verdict' },
  { id: 'tool', label: 'Tool' },
  { id: 'rule', label: 'Rule' },
  { id: 'project', label: 'Project' },
  { id: 'decided_by', label: 'Decided by' },
]);

export const RANGES = Object.freeze([
  { value: 86400000, label: 'Last 24 h' },
  { value: 7 * 86400000, label: 'Last 7 days' },
  { value: 14 * 86400000, label: 'Last 14 days' },
]);
export const DEFAULT_RANGE_MS = RANGES[1].value;
export const PAGE_SIZE = 120;
/** The bars show at least this many days, so the 24 h range still draws a shape. */
export const MIN_BAR_DAYS = 7;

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
  return FACETS.flatMap((f) => (selected[f.id] ?? []).map((v) => ({ id: `${f.id}\u0000${v}`, label: `${f.label}: ${f.id === 'decided_by' ? (BY_LABELS[/** @type {keyof typeof BY_LABELS} */ (v)] ?? v) : v}` })));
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

/**
 * The days of the chart without the empty ones before the first call, so a young log does not draw a row of nothing.
 * @param {readonly { allow: number, ask: number, deny: number }[]} series Oldest first.
 * @returns {{ allow: number, ask: number, deny: number }[]}
 */
export function trimEmptyDays(series) {
  const first = series.findIndex((d) => d.allow + d.ask + d.deny > 0);
  return first < 0 ? [] : series.slice(first);
}
