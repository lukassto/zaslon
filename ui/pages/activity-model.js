/** Filter state of the Activity page: which facet values are on, the chips for them and the query for the server. */
import { BY_LABELS } from '../components/explain/index.js';

/** @typedef {Record<string, readonly string[]>} Selection Facet id to the selected values. */

/** The facets in display order. The server owns the values; the page owns the words. */
export const FACETS = Object.freeze([
  { id: 'verdict', label: 'Verdict', labels: /** @type {Record<string, string>} */ ({}) },
  { id: 'by', label: 'Decided by', labels: /** @type {Record<string, string>} */ (BY_LABELS) },
  { id: 'agent', label: 'Agent', labels: {} },
  { id: 'sub', label: 'Subagent type', labels: {} },
  { id: 'session', label: 'Session', labels: {} },
  { id: 'tool', label: 'Tool', labels: {} },
  { id: 'rule', label: 'Rule', labels: {} },
  { id: 'via', label: 'Confirmed via', labels: { ui: 'ui', cli: 'cli', none: 'no approval' } },
]);

export const RANGES = Object.freeze([
  { value: 86400000, label: 'Last 24 h' },
  { value: 7 * 86400000, label: 'Last 7 days' },
  { value: 14 * 86400000, label: 'Last 14 days' },
]);
export const DEFAULT_RANGE_MS = RANGES[1].value;
export const PAGE_SIZE = 120;

/** @param {string} facet @param {string} value */
export const labelOf = (facet, value) => FACETS.find((f) => f.id === facet)?.labels[value] ?? value;

/**
 * @param {Selection} selected
 * @param {string} facet
 * @param {string} value
 * @returns {Selection} A new selection with the value switched.
 */
export function toggle(selected, facet, value) {
  const list = selected[facet] ?? [];
  const next = list.includes(value) ? list.filter((v) => v !== value) : [...list, value];
  const out = { ...selected, [facet]: next };
  if (!next.length) delete out[facet];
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
  return FACETS.flatMap((f) => (selected[f.id] ?? []).map((v) => ({ id: `${f.id}\u0000${v}`, label: `${f.label}: ${labelOf(f.id, v)}` })));
}

/**
 * @param {{ selected: Selection, q: string, rangeMs: number, shown: number }} state
 * @returns {import('../api/types.js').AuditQuery}
 */
export function queryOf({ selected, q, rangeMs, shown }) {
  return { rangeMs, q: q || undefined, filters: selected, limit: shown };
}
