/** Activity: every decision of the guard, a filter row, the chart, a folded summary and the log that loads as it is read. */
import { clock } from '../lib/clock.js';
import { formatDay, formatHm } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { ui } from '../index.js';
import { entryRow } from '../app/entryrow.js';
import { createPager } from './activity-pager.js';
import { createRowList } from './activity-list.js';
import { createBackToTop } from './activity-top.js';
import { createExportMenu } from './activity-export.js';
import { createLive } from './activity-live.js';
import { createSummary } from './activity-summary.js';
import { createAutoLoad, footOf } from './pager-foot.js';
import { syncParams } from '../lib/urlstate.js';
import { AUTO_LOAD_CAP, DEFAULT_RANGE_MS, PRIMARY_FACETS, RANGES, axisLabels, filterWords, fromParams, groupsOf, histogram, paramsOf, queryOf, rangeLabel, toggle } from './activity-model.js';

const SEARCH_DELAY_MS = 150;
/** @param {number} ts @returns {string} The day heading a row sits under. */
const dayOf = (ts) => formatDay(ts, clock().now());
/** @param {number} rangeMs @returns {string} The id of the range, for the texts that name it. */
const rangeId = (rangeMs) => RANGES.find((r) => r.value === rangeMs)?.id ?? 'week';

/**
 * The chart follows the search, the filters and the range, like the list. Its bars are hours, or a few hours for a long range.
 * @param {ReturnType<typeof ui.Hourbars>} bars
 * @param {import('../api/types.js').AuditResult['series']} series
 * @param {number} rangeMs
 */
function paintBars(bars, series, rangeMs) {
  const { bars: hours, step } = histogram(series, clock().now(), rangeMs);
  bars.update(hours, step);
  bars.labels(axisLabels(rangeMs, step));
  bars.hint(t(`activity.export.range.${rangeId(rangeMs)}`));
}

/** The words below the list: they name decisions. A function, so they follow the language and the range. */
const footWords = (/** @type {() => number} */ rangeMs) => ({
  cap: (/** @type {number} */ n) => t('activity.cap.note', { n }),
  capMore: t('activity.cap.more'),
  more: (/** @type {number} */ n) => t('activity.show_more', { n }),
  end: () => t(`activity.end.${rangeId(rangeMs())}`),
  loading: t('activity.loading'),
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
  let total = 0;
  const exporter = createExportMenu(ctx, () => queryOf(state), () => filterWords(state));
  ctx.setHeader({ title: t('page.activity.title'), sub: t('page.activity.hint'), menu: exporter.el });

  const bars = ui.Hourbars({ labels: axisLabels(DEFAULT_RANGE_MS, 4), title: t('activity.chart.title'), hint: t(`activity.export.range.${rangeId(DEFAULT_RANGE_MS)}`) });
  const summary = createSummary(ctx, { onDecidedBy: (v) => change(() => { state.selected = toggle(state.selected, 'decided_by', v); }), onStop: (rule) => change(() => { state.selected = rule ? { verdict: ['deny'], rule: [rule] } : { verdict: ['deny'] }; }) });
  const feed = ui.Feed({ variant: 'audit', onFlush: () => live.flush() });
  const count = ui.Text({ text: '', num: true, tone: 'dim' });
  const search = ui.Input({ kind: 'search', size: 'sm', label: t('activity.search.label'), placeholder: t('activity.search.placeholder'), onInput: (v) => { clock().clearTimeout(typing); typing = clock().setTimeout(() => change(() => { state.q = v; }), SEARCH_DELAY_MS); } });
  const period = ui.Segmented({ items: RANGES.map((r) => ({ value: String(r.value), label: rangeLabel(r) })), value: String(state.rangeMs), onChange: (v) => change(() => { state.rangeMs = RANGES.find((r) => String(r.value) === v)?.value ?? state.rangeMs; }) });
  const filters = ui.Filterbar({ lead: [search, period.el], primary: PRIMARY_FACETS, onPick: (facet, value) => change(() => { state.selected = toggle(state.selected, facet, value); }), onClear: () => { search.value = ''; change(() => { state.selected = {}; state.q = ''; }); } });
  const list = createRowList({
    feed,
    dayOf,
    makeRow: (e, run) => entryRow(e, { onOpen: ctx.openEntry, onRule: (x) => ctx.go('rules', { from: x.id }), day: true, pip: true, repeat: run ? { count: run.count, since: formatHm(run.oldest) } : undefined }),
    makeEmpty: () => ui.Empty({ text: t('activity.empty'), action: ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Button({ label: t('filterbar.clear'), size: 'sm', onClick: () => filters.clear() }), ui.Cli({ text: 'zaslon audit --since 7d' })] }) }),
  });
  const live = createLive({ api: ctx.api, feed, list, filters: () => state, onArrive: () => { total += 1; paintCount(); } });
  const pager = createPager({ fetchPage: (cursor, signal) => ctx.api.audit(queryOf(state, { cursor, signal })), onChange: paint });
  /** The page near the end of the list asks for the next one before the reader gets there. */
  const auto = createAutoLoad({ pager, cap: autoLoadCap });

  /** @param {() => void} mutate */
  function change(mutate) {
    mutate();
    syncParams('activity', paramsOf(state.selected));
    live.drop();
    void pager.reset();
  }

  function paintCount() {
    count.textContent = t('activity.count', { n: total });
  }

  /**
   * @param {import('./activity-pager.js').PagerState} s
   * @param {import('../api/types.js').AuditResult | null} result The page that was just applied, if any.
   */
  function paint(s, result) {
    if (result && s.epoch !== epoch) {
      paintBars(bars, result.series, state.rangeMs);
      filters.update(groupsOf(result.facets), state.selected);
      summary.paintDecided(result.facets.decided_by ?? {});
      void summary.paintStops(state.rangeMs);
      list.rebuild(s.rows);
      // A new selection starts at the top of the list. The first paint leaves the scroll alone:
      // the page already opens at its top, and 'nearest' on a column taller than the window scrolled it down.
      if (epoch !== -1) page.scrollIntoView?.({ block: 'start' });
      epoch = s.epoch;
    } else if (result) list.extend(s.rows);
    if (result) { total = s.total; paintCount(); }
    feed.foot(footOf(s, { observed: auto.observed, cap: autoLoadCap, more: () => void pager.more(), retry: () => void pager.retry() }, footWords(() => state.rangeMs)));
    auto.refresh();
  }

  const log = ui.Stack({ gap: 'xs', children: [count, feed.el] });
  const page = ui.Stack({ gap: 'lg', children: [filters.el, bars.el, summary.el, log] });
  auto.watch(feed.foot(ui.Text({ text: t('common.loading'), tone: 'dim' })));
  const top = createBackToTop({ host: feed.el });
  feed.list.after(top.el);
  void pager.reset();
  return {
    el: page,
    focusSearch: () => search.focus(),
    destroy: () => { clock().clearTimeout(typing); pager.dispose(); auto.dispose(); top.dispose(); live.dispose(); filters.destroy(); },
  };
}
