/** Activity: the audit with facets, a search box, a range, a chart and the explain drawer on every row. */
import { clock } from '../lib/clock.js';
import { formatDay, formatHm } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { ui } from '../index.js';
import { entryRow } from '../app/entryrow.js';
import { createPager } from './activity-pager.js';
import { createRowList } from './activity-list.js';
import { createBackToTop } from './activity-top.js';
import { AUTO_LOAD_CAP, DEFAULT_RANGE_MS, FACETS, OPEN_FACETS, RANGES, axisLabels, chipsOf, facetLabel, fromParams, histogram, jsonLines, mayAutoLoad, queryOf, rangeLabel, toggle, valueLabel } from './activity-model.js';

const SEARCH_DELAY_MS = 150;
const FACET_TOP = 4;
/** How far before the end of the list the next page is asked for. */
const LOOKAHEAD = '600px 0px';
/** @param {number} ts @returns {string} The day heading a row sits under. */
const dayOf = (ts) => formatDay(ts, clock().now());

/**
 * The contract has no export route, so the file holds the rows that are loaded.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {() => readonly import('../api/types.js').Entry[]} loaded
 */
function exportButton(ctx, loaded) {
  return ui.Button({ label: t('activity.export'), size: 'sm', href: '#', download: 'zaslon-audit-filtered.jsonl', onClick: (e) => {
    /** @type {HTMLAnchorElement} */ (e.currentTarget).href = URL.createObjectURL(new Blob([jsonLines(loaded())], { type: 'application/x-ndjson' }));
    ctx.toast(t('activity.exported', { n: loaded().length }), { kind: 'info' });
  } });
}

/**
 * The chart follows the search, the facets and the range, like the list. Its bars are hours, or a few hours for a long range.
 * @param {ReturnType<typeof ui.Hourbars>} bars
 * @param {import('../api/types.js').AuditResult['series']} series
 * @param {number} rangeMs
 */
function paintBars(bars, series, rangeMs) {
  const { bars: hours, step } = histogram(series, clock().now(), rangeMs);
  bars.update(hours, step);
  bars.labels(axisLabels(rangeMs, step));
}

/**
 * One page of the list. The first page of a selection also carries the hourly series, which paint() draws; later pages only add rows. Both ask for the server's default page length.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ selected: import('./activity-model.js').Selection, q: string, rangeMs: number }} state
 * @param {{ cursor?: string, signal: AbortSignal }} page
 */
async function fetchRows(ctx, state, { cursor, signal }) {
  return ctx.api.audit(queryOf(state, { cursor, signal }));
}

/**
 * What sits below the list: an error with retry, a quiet loading word, the end, or a button. The button shows without
 * an observer, and past the auto-load cap, where a note also says how to find things instead of scrolling.
 * @param {import('./activity-pager.js').PagerState} s
 * @param {{ observed: boolean, cap: number, more: () => void, retry: () => void }} on
 * @returns {Node | null}
 */
function footOf(s, on) {
  if (s.status === 'error') return ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Text({ text: s.error, tone: 'note' }), ui.Button({ label: t('common.retry'), size: 'sm', onClick: on.retry })] });
  if (s.status === 'loading') return ui.Text({ text: t('common.loading'), tone: 'dim' });
  if (s.next && !mayAutoLoad(s.rows.length, on.cap)) return ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Text({ text: t('activity.cap.note', { n: s.rows.length }), tone: 'dim' }), ui.Button({ label: t('activity.cap.more'), size: 'sm', onClick: on.more })] });
  if (s.next) return on.observed ? null : ui.Button({ label: t('activity.show_more', { n: s.total - s.rows.length }), onClick: on.more });
  return s.rows.length ? ui.Text({ text: t('activity.end', { n: s.total }), tone: 'dim' }) : null;
}

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ autoLoadCap?: number }} [options] The row count after which loading needs a click; tests lower it.
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx, { autoLoadCap = AUTO_LOAD_CAP } = {}) {
  const state = { selected: fromParams(ctx.params), q: '', rangeMs: DEFAULT_RANGE_MS };
  /** @type {unknown} */ let typing = null;
  /** @type {readonly import('../api/types.js').Entry[]} */ let rows = [];
  let epoch = -1;
  const facets = ui.Facets({ topN: FACET_TOP, open: OPEN_FACETS, onToggle: (facet, value) => change(() => { state.selected = toggle(state.selected, facet, value); }) });
  const chips = ui.FilterChips({ onRemove: (id) => { const [facet, value] = id.split('\u0000'); change(() => { state.selected = toggle(state.selected, facet, value); }); } });
  const bars = ui.Hourbars({ labels: axisLabels(DEFAULT_RANGE_MS, 4) });
  const feed = ui.Feed({ variant: 'audit' });
  const count = ui.Text({ text: '', num: true, tone: 'dim' });
  const search = ui.Input({ kind: 'search', label: t('activity.search.label'), placeholder: t('activity.search.placeholder'), onInput: (v) => { clock().clearTimeout(typing); typing = clock().setTimeout(() => change(() => { state.q = v; }), SEARCH_DELAY_MS); } });
  const range = ui.Input({ kind: 'select', label: t('activity.range.label'), options: RANGES.map((r) => ({ value: String(r.value), label: rangeLabel(r) })), value: String(state.rangeMs), onInput: (v) => change(() => { state.rangeMs = RANGES.find((r) => String(r.value) === v)?.value ?? state.rangeMs; }) });
  const exporter = exportButton(ctx, () => rows);
  const list = createRowList({
    feed,
    dayOf,
    makeRow: (e, run) => entryRow(e, { onOpen: ctx.openEntry, day: true, repeat: run ? { count: run.count, since: formatHm(run.oldest) } : undefined }),
    makeEmpty: () => ui.Empty({ text: t('activity.empty'), action: ui.Cli({ text: 'zaslon audit --since 7d' }) }),
  });
  const pager = createPager({ fetchPage: (cursor, signal) => fetchRows(ctx, state, { cursor, signal }), onChange: paint });
  /** The page near the end of the list asks for the next one before the reader gets there. */
  const watcher = typeof IntersectionObserver === 'function' ? new IntersectionObserver((hits) => { if (hits.some((x) => x.isIntersecting) && mayAutoLoad(pager.state.rows.length, autoLoadCap)) void pager.more(); }, { rootMargin: LOOKAHEAD }) : null;
  /** @type {Element | null} */ let watched = null;

  /** @param {() => void} mutate */
  function change(mutate) {
    mutate();
    void pager.reset();
  }

  /**
   * @param {import('./activity-pager.js').PagerState} s
   * @param {import('../api/types.js').AuditResult | null} result The page that was just applied, if any.
   */
  function paint(s, result) {
    if (result && s.epoch !== epoch) {
      paintBars(bars, result.series, state.rangeMs);
      paintFacets(result.facets);
      chips.update(chipsOf(state.selected));
      list.rebuild(s.rows);
      // A new selection starts at the top of the list. The first paint leaves the scroll alone:
      // the page already opens at its top, and 'nearest' on a column taller than the window scrolled it down.
      if (epoch !== -1) main.scrollIntoView?.({ block: 'start' });
      epoch = s.epoch;
    } else if (result) list.extend(s.rows);
    rows = s.rows;
    if (result) count.textContent = t('activity.count', { n: s.total });
    feed.foot(footOf(s, { observed: Boolean(watcher), cap: autoLoadCap, more: () => void pager.more(), retry: () => void pager.retry() }));
    // A fresh look at the end marker: it may still be in view after a short page, which the observer would not report again.
    if (watcher && watched) { watcher.unobserve(watched); watcher.observe(watched); }
  }

  /** @param {import('../api/types.js').AuditResult['facets']} counts */
  function paintFacets(counts) {
    facets.update(FACETS.map((f) => ({ id: f.id, label: facetLabel(f.id), options: Object.entries(counts[f.id] ?? {}).filter(([v]) => v).sort((a, b) => b[1] - a[1]).map(([value, n]) => ({ value, label: valueLabel(f.id, value), count: n, ...(f.id === 'verdict' ? { verdict: /** @type {'allow'} */ (value) } : {}) })) })), state.selected);
  }

  const toolbar = ui.Stack({ dir: 'row', gap: 'sm', children: [search, range, exporter, count] });
  const main = ui.Stack({ gap: 'xs', children: [toolbar, chips.el, bars.el, feed.el] });
  watched = feed.foot(ui.Text({ text: t('common.loading'), tone: 'dim' }));
  watcher?.observe(watched);
  const top = createBackToTop({ host: feed.el });
  feed.el.insertBefore(top.el, feed.list);
  void pager.reset();
  return {
    el: ui.Stack({ dir: 'aside', gap: 'lg', children: [facets.el, main] }),
    focusSearch: () => search.focus(),
    destroy: () => { clock().clearTimeout(typing); pager.dispose(); watcher?.disconnect(); top.dispose(); },
  };
}
