/** Filter state of the Activity page: which facet values are on, the chips for them and the query for the server. */
import { decidedBy, hostLabel } from '../lib/audit.js';
import { homePath, shortSession } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { decidedByLabel } from './activity-labels.js';

/** @typedef {Record<string, readonly string[]>} Selection Facet id to the selected values. */

/** The facets the server counts, in display order. The server owns the values; the page owns the words. */
export const FACETS = Object.freeze(['verdict', 'decided_by', 'project', 'agent', 'subagent', 'session', 'tool', 'rule', 'confirmed_by'].map((id) => ({ id })));

/** @param {string} id A facet id. @returns {string} The heading of the facet. */
export const facetLabel = (id) => t(`activity.facet.${id}`);

/** The filters that always show as chips in the filter row; the other facets fold behind "More filters". */
export const PRIMARY_FACETS = Object.freeze(['verdict', 'decided_by', 'project', 'rule']);

const CONFIRMED = Object.freeze(['ui', 'cli', 'none']);

/**
 * @param {string} facet
 * @param {string} value The value as the server counts it.
 * @returns {string} The words for a facet value.
 */
export function valueLabel(facet, value) {
  switch (facet) {
    case 'decided_by': return decidedByLabel(value) ?? value;
    case 'agent': return hostLabel(value) || value;
    case 'session': return shortSession(value);
    case 'project': return homePath(value);
    case 'confirmed_by': return CONFIRMED.includes(value) ? t(`activity.confirmed.${value}`) : value;
    default: return value;
  }
}

export const RANGES = Object.freeze([
  { value: 86400000, id: 'day' },
  { value: 7 * 86400000, id: 'week' },
  { value: 14 * 86400000, id: 'fortnight' },
]);

/** @param {{ id: string }} range @returns {string} The words of a range choice. */
export const rangeLabel = (range) => t(`activity.range.${range.id}`);
export const DEFAULT_RANGE_MS = RANGES[1].value;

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

/** @param {Selection} selected @returns {Record<string, string>} The address parameters of a selection, one value per facet like the server filters. */
export function paramsOf(selected) {
  return Object.fromEntries(FACETS.flatMap((f) => (selected[f.id]?.length ? [[f.id, selected[f.id][0]]] : [])));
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
  return FACETS.flatMap((f) => (selected[f.id] ?? []).map((v) => ({ id: `${f.id}\u0000${v}`, label: t('activity.chip', { facet: facetLabel(f.id), value: valueLabel(f.id, v) }) })));
}

/**
 * @param {{ selected: Selection, q: string, rangeMs: number }} state
 * @param {{ limit?: number, cursor?: string, signal?: AbortSignal }} [page]
 * @returns {import('../api/types.js').AuditQuery}
 */
export function queryOf({ selected, q, rangeMs }, page = {}) {
  return { rangeMs, q: q || undefined, filters: selected, ...page };
}

/**
 * The range, the facet values and the search of a state in one line, so a toast can say what an export holds.
 * @param {{ selected: Selection, q: string, rangeMs: number }} state
 * @returns {string}
 */
export function filterWords({ selected, q, rangeMs }) {
  const range = RANGES.find((r) => r.value === rangeMs);
  const parts = [range ? t(`activity.export.range.${range.id}`) : '', ...chipsOf(selected).map((c) => c.label), q ? t('activity.export.filter.search', { q }) : ''];
  return parts.filter(Boolean).join(', ');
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
  const back = hours <= 24 ? t('activity.axis.hours_ago', { n: hours }) : t('activity.axis.days_ago', { n: hours / 24 });
  return [back, t('activity.axis.per_bar', { step }), t('activity.axis.now')];
}

/**
 * Automatic loading stops after this many rows. A very long list slows the page down, and it is not how anyone finds a
 * call: the range, the facets and the search are. Past the cap the reader loads one page per click.
 */
export const AUTO_LOAD_CAP = 500;

/**
 * @param {number} loaded Rows in the list.
 * @param {number} [cap]
 * @returns {boolean} Whether the next page may load by itself.
 */
export const mayAutoLoad = (loaded, cap = AUTO_LOAD_CAP) => loaded < cap;

/**
 * The groups of the filter row: every facet the server counted, its values with counts, most frequent first.
 * @param {import('../api/types.js').AuditResult['facets']} counts
 * @returns {{ id: string, label: string, options: { value: string, label: string, count: number, verdict?: 'allow' | 'ask' | 'deny' }[] }[]}
 */
export function groupsOf(counts) {
  return FACETS.map((f) => ({
    id: f.id,
    label: facetLabel(f.id),
    options: Object.entries(counts[f.id] ?? {}).filter(([v]) => v).sort((a, b) => b[1] - a[1]).map(([value, n]) => ({ value, label: valueLabel(f.id, value), count: n, ...(f.id === 'verdict' ? { verdict: /** @type {'allow'} */ (value) } : {}) })),
  }));
}

/**
 * Whether a decision that arrives live belongs in the list as the filters and the search have it, so a new row never
 * shows up under a filter it would not pass. A facet the entry cannot answer (the subagent type, the confirming
 * surface) keeps the row out: it is better to miss one live row than to show a wrong one, and a reload has it.
 * @param {import('../api/types.js').Entry} e
 * @param {{ selected: Selection, q: string }} state
 * @returns {boolean}
 */
export function matchesLive(e, { selected, q }) {
  /** @type {Record<string, string>} */
  const own = { verdict: e.verdict, decided_by: decidedBy(e), project: e.project, agent: e.host, session: e.session, tool: e.tool, rule: e.rule };
  for (const [facet, values] of Object.entries(selected)) {
    if (!values.length) continue;
    if (!(facet in own) || !values.includes(own[facet])) return false;
  }
  return !q || `${e.cmd} ${e.rule}`.toLowerCase().includes(q.toLowerCase());
}
