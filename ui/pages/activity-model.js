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
