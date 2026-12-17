/** Activity: the audit with facets, a search box, a range, a chart and the explain drawer on every row. */
import { clock } from '../lib/clock.js';
import { formatDay, formatHm } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { ui } from '../index.js';
import { entryRow } from '../app/entryrow.js';
import { createPager } from './activity-pager.js';
import { createRowList } from './activity-list.js';
import { createBackToTop } from './activity-top.js';
import { createExportMenu } from './activity-export.js';
import { createAutoLoad, footOf } from './pager-foot.js';
import { syncParams } from '../lib/urlstate.js';
import { AUTO_LOAD_CAP, DEFAULT_RANGE_MS, FACETS, OPEN_FACETS, RANGES, axisLabels, chipsOf, facetLabel, filterWords, fromParams, histogram, paramsOf, queryOf, rangeLabel, toggle, valueLabel } from './activity-model.js';

const SEARCH_DELAY_MS = 150;
const FACET_TOP = 4;
/** @param {number} ts @returns {string} The day heading a row sits under. */
const dayOf = (ts) => formatDay(ts, clock().now());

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

/** The words below the list: they name entries. A function, so they follow the language. */
const footWords = () => ({
  cap: (/** @type {number} */ n) => t('activity.cap.note', { n }),
  capMore: t('activity.cap.more'),
  more: (/** @type {number} */ n) => t('activity.show_more', { n }),
  end: (/** @type {number} */ n) => t('activity.end', { n }),
});

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ autoLoadCap?: number }} [options] The row count after which loading needs a click; tests lower it.
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx, { autoLoadCap = AUTO_LOAD_CAP } = {}) {
  const state = { selected: fromParams(ctx.params), q: '', rangeMs: DEFAULT_RANGE_MS };
  /** @type {unknown} */ let typing = null;
  let epoch = -1;
  const facets = ui.Facets({ topN: FACET_TOP, open: OPEN_FACETS, onToggle: (facet, value) => change(() => { state.selected = toggle(state.selected, facet, value); }) });
  const chips = ui.FilterChips({ onRemove: (id) => { const [facet, value] = id.split('\u0000'); change(() => { state.selected = toggle(state.selected, facet, value); }); } });
  const bars = ui.Hourbars({ labels: axisLabels(DEFAULT_RANGE_MS, 4) });
  const feed = ui.Feed({ variant: 'audit' });
  const count = ui.Text({ text: '', num: true, tone: 'dim' });
  const search = ui.Input({ kind: 'search', label: t('activity.search.label'), placeholder: t('activity.search.placeholder'), onInput: (v) => { clock().clearTimeout(typing); typing = clock().setTimeout(() => change(() => { state.q = v; }), SEARCH_DELAY_MS); } });
  const range = ui.Input({ kind: 'select', label: t('activity.range.label'), options: RANGES.map((r) => ({ value: String(r.value), label: rangeLabel(r) })), value: String(state.rangeMs), onInput: (v) => change(() => { state.rangeMs = RANGES.find((r) => String(r.value) === v)?.value ?? state.rangeMs; }) });
  const exporter = createExportMenu(ctx, () => queryOf(state), () => filterWords(state));
  const list = createRowList({
    feed,
    dayOf,
    makeRow: (e, run) => entryRow(e, { onOpen: ctx.openEntry, onRule: (x) => ctx.go('rules', { from: x.id }), day: true, repeat: run ? { count: run.count, since: formatHm(run.oldest) } : undefined }),
    makeEmpty: () => ui.Empty({ text: t('activity.empty'), action: ui.Cli({ text: 'zaslon audit --since 7d' }) }),
  });
  const pager = createPager({ fetchPage: (cursor, signal) => fetchRows(ctx, state, { cursor, signal }), onChange: paint });
  /** The page near the end of the list asks for the next one before the reader gets there. */
  const auto = createAutoLoad({ pager, cap: autoLoadCap });

  /** @param {() => void} mutate */
  function change(mutate) {
    mutate();
    syncParams('activity', paramsOf(state.selected));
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
    if (result) count.textContent = t('activity.count', { n: s.total });
    feed.foot(footOf(s, { observed: auto.observed, cap: autoLoadCap, more: () => void pager.more(), retry: () => void pager.retry() }, footWords()));
    auto.refresh();
  }

  /** @param {import('../api/types.js').AuditResult['facets']} counts */
  function paintFacets(counts) {
    facets.update(FACETS.map((f) => ({ id: f.id, label: facetLabel(f.id), options: Object.entries(counts[f.id] ?? {}).filter(([v]) => v).sort((a, b) => b[1] - a[1]).map(([value, n]) => ({ value, label: valueLabel(f.id, value), count: n, ...(f.id === 'verdict' ? { verdict: /** @type {'allow'} */ (value) } : {}) })) })), state.selected);
  }

  const toolbar = ui.Stack({ dir: 'row', gap: 'sm', children: [search, range, exporter.el, count] });
  const main = ui.Stack({ gap: 'xs', children: [toolbar, chips.el, bars.el, feed.el] });
  auto.watch(feed.foot(ui.Text({ text: t('common.loading'), tone: 'dim' })));
  const top = createBackToTop({ host: feed.el });
  feed.list.after(top.el);
  void pager.reset();
  return {
    el: ui.Stack({ dir: 'aside', gap: 'lg', children: [facets.el, main] }),
    focusSearch: () => search.focus(),
    destroy: () => { clock().clearTimeout(typing); pager.dispose(); auto.dispose(); top.dispose(); },
  };
}
