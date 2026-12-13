/** Activity: the audit with facets, a search box, a range, a chart and the explain drawer on every row. */
import { clock } from '../lib/clock.js';
import { formatCount, formatDay, formatHm } from '../lib/format.js';
import { ui } from '../index.js';
import { entryRow } from '../app/entryrow.js';
import { BY_LABELS } from '../lib/audit.js';
import { DEFAULT_RANGE_MS, FACETS, MIN_BAR_DAYS, PAGE_SIZE, RANGES, chipsOf, collapseRuns, fromParams, jsonLines, queryOf, toggle, trimEmptyDays } from './activity-model.js';

const SEARCH_DELAY_MS = 150;
const FACET_TOP = 4;
const DAY_MS = 86400000;
/** @param {number} ts @returns {string} The day heading a row sits under. */
const dayOf = (ts) => formatDay(ts, clock().now());

/**
 * The contract has no export route, so the file holds the rows that are loaded.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {() => readonly import('../api/types.js').Entry[]} loaded
 */
function exportButton(ctx, loaded) {
  return ui.Button({ label: 'Export JSONL', size: 'sm', href: '#', download: 'zaslon-audit-filtered.jsonl', onClick: (e) => {
    /** @type {HTMLAnchorElement} */ (e.currentTarget).href = URL.createObjectURL(new Blob([jsonLines(loaded())], { type: 'application/x-ndjson' }));
    ctx.toast(`Exported ${formatCount(loaded().length)} loaded rows (read-only, nothing written to state)`, { kind: 'info' });
  } });
}

/**
 * The chart covers the days the log has: empty days before the first call are cut and the left label says how far back it reaches.
 * One day is no chart, so it hides.
 * @param {ReturnType<typeof ui.Hourbars>} bars
 * @param {readonly { allow: number, ask: number, deny: number }[]} series
 */
function paintBars(bars, series) {
  const days = trimEmptyDays(series);
  bars.update(days);
  bars.labels([days.length > 1 ? `${days.length - 1} days ago` : '', 'allow, ask and deny per day', 'today']);
  bars.el.hidden = days.length < 2;
}

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx) {
  const state = { selected: fromParams(ctx.params), q: '', rangeMs: DEFAULT_RANGE_MS };
  let serial = 0;
  /** @type {unknown} */ let typing = null;
  /** @type {import('../api/types.js').Entry[]} */ let rows = [];
  let total = 0;
  let next = '';
  const facets = ui.Facets({ topN: FACET_TOP, open: ['verdict', 'tool'], onToggle: (facet, value) => change(() => { state.selected = toggle(state.selected, facet, value); }) });
  const chips = ui.FilterChips({ onRemove: (id) => { const [facet, value] = id.split('\u0000'); change(() => { state.selected = toggle(state.selected, facet, value); }); } });
  const bars = ui.Hourbars({ unit: 'd', labels: ['days ago', 'allow, ask and deny per day', 'today'] });
  const feed = ui.Feed({ variant: 'audit' });
  const count = ui.Text({ text: '', num: true, tone: 'dim' });
  const search = ui.Input({ kind: 'search', label: 'Search audit', placeholder: 'Search commands and rules ( / )', onInput: (v) => { clock().clearTimeout(typing); typing = clock().setTimeout(() => change(() => { state.q = v; }), SEARCH_DELAY_MS); } });
  const range = ui.Input({ kind: 'select', label: 'Time range', options: RANGES.map((r) => r.label), value: RANGES.find((r) => r.value === state.rangeMs)?.label, onInput: (label) => change(() => { state.rangeMs = RANGES.find((r) => r.label === label)?.value ?? state.rangeMs; }) });
  const exporter = exportButton(ctx, () => rows);

  /** @param {() => void} mutate */
  function change(mutate) {
    mutate();
    void load(false);
  }

  /** @param {boolean} more Fetch the next page instead of starting over. */
  async function load(more) {
    const mine = ++serial;
    const cursor = more ? next : undefined;
    const days = Math.max(MIN_BAR_DAYS, Math.ceil(state.rangeMs / DAY_MS));
    const [result, overview] = await Promise.all([ctx.api.audit(queryOf(state, { limit: PAGE_SIZE, cursor })), more ? null : ctx.api.overview(days)]);
    if (mine !== serial) return;
    rows = more ? [...rows, ...result.rows] : [...result.rows];
    total = result.total;
    next = result.next;
    if (overview) paintBars(bars, overview.series);
    if (!more) paintFacets(result.facets);
    count.textContent = `${formatCount(total)} entries`;
    chips.update(chipsOf(state.selected));
    list();
  }

  /** @param {import('../api/types.js').AuditResult['facets']} counts */
  function paintFacets(counts) {
    facets.update(FACETS.map((f) => ({ id: f.id, label: f.label, options: Object.entries(counts[f.id] ?? {}).filter(([v]) => v).sort((a, b) => b[1] - a[1]).map(([value, n]) => ({ value, label: f.id === 'decided_by' ? (BY_LABELS[/** @type {keyof typeof BY_LABELS} */ (value)] ?? value) : value, count: n, ...(f.id === 'verdict' ? { verdict: /** @type {'allow'} */ (value) } : {}) })) })), state.selected);
  }

  function list() {
    feed.reset();
    if (!rows.length) {
      feed.list.appendChild(ui.Empty({ text: 'No entries match these filters.', action: ui.Cli({ text: 'zaslon audit --since 7d' }) }));
      return;
    }
    let day = '';
    for (const { entry: e, count, oldest } of collapseRuns(rows, dayOf)) {
      const label = dayOf(e.ts);
      if (label !== day) { day = label; feed.dayhead(label); }
      feed.append(entryRow(e, { onOpen: ctx.openEntry, day: true, repeat: count > 1 ? { count, since: formatHm(oldest) } : undefined }));
    }
    if (next) feed.more(`Show more (${formatCount(total - rows.length)})`, () => void load(true));
  }

  void load(false);
  const toolbar = ui.Stack({ dir: 'row', gap: 'sm', children: [search, range, exporter, count] });
  const main = ui.Stack({ gap: 'xs', children: [toolbar, chips.el, bars.el, feed.el] });
  return {
    el: ui.Stack({ dir: 'aside', gap: 'lg', children: [facets.el, main] }),
    focusSearch: () => search.focus(),
    destroy: () => clock().clearTimeout(typing),
  };
}
