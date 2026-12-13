/** Activity: the audit with facets, a search box, a range, an hourly chart and the explain drawer on every row. */
import { clock } from '../lib/clock.js';
import { formatCount, formatDay } from '../lib/format.js';
import { ui } from '../index.js';
import { entryRow } from '../app/entryrow.js';
import { DEFAULT_RANGE_MS, FACETS, PAGE_SIZE, RANGES, chipsOf, fromParams, labelOf, queryOf, toggle } from './activity-model.js';

const SEARCH_DELAY_MS = 150;
const FACET_TOP = 4;

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx) {
  const state = { selected: fromParams(ctx.params), q: '', rangeMs: DEFAULT_RANGE_MS, shown: PAGE_SIZE };
  let serial = 0;
  /** @type {unknown} */ let typing = null;
  /** @type {import('../api/types.js').AuditResult | null} */ let last = null;
  const facets = ui.Facets({ topN: FACET_TOP, open: ['verdict', 'by'], onToggle: (facet, value) => change(() => { state.selected = toggle(state.selected, facet, value); }) });
  const chips = ui.FilterChips({ onRemove: (id) => { const [facet, value] = id.split('\u0000'); change(() => { state.selected = toggle(state.selected, facet, value); }); } });
  const bars = ui.Hourbars({ labels: ['24 h ago', 'asks and denies per hour', 'now'] });
  const feed = ui.Feed({ variant: 'audit' });
  const count = ui.Text({ text: '', num: true, tone: 'dim' });
  const search = ui.Input({ label: 'Search audit', placeholder: 'Search commands and rules ( / )', onInput: (v) => { clock().clearTimeout(typing); typing = clock().setTimeout(() => change(() => { state.q = v; }), SEARCH_DELAY_MS); } });
  const range = ui.Input({ kind: 'select', label: 'Time range', options: RANGES.map((r) => r.label), value: RANGES.find((r) => r.value === state.rangeMs)?.label, onInput: (label) => change(() => { state.rangeMs = RANGES.find((r) => r.label === label)?.value ?? state.rangeMs; }) });
  const exporter = ui.Button({ label: 'Export JSONL', size: 'sm', href: '#', download: 'zaslon-audit-filtered.jsonl', onClick: (e) => {
    /** @type {HTMLAnchorElement} */ (e.currentTarget).href = ctx.api.auditExportUrl(queryOf({ ...state, shown: 0 }));
    ctx.toast(`Exported ${formatCount(last?.total ?? 0)} rows (read-only, nothing written to state)`, { kind: 'info' });
  } });

  /** @param {() => void} mutate */
  function change(mutate) {
    mutate();
    state.shown = PAGE_SIZE;
    void load();
  }

  async function load() {
    const mine = ++serial;
    const result = await ctx.api.audit(queryOf(state));
    if (mine !== serial) return;
    last = result;
    paint(result);
  }

  /** @param {import('../api/types.js').AuditResult} result */
  function paint(result) {
    facets.update(FACETS.map((f) => ({ id: f.id, label: f.label, options: Object.entries(result.facets[f.id] ?? {}).sort((a, b) => b[1] - a[1]).map(([value, n]) => ({ value, label: labelOf(f.id, value), count: n, ...(f.id === 'verdict' ? { verdict: /** @type {'allow'} */ (value) } : {}) })) })), state.selected);
    chips.update(chipsOf(state.selected));
    bars.update(result.hours);
    count.textContent = `${formatCount(result.total)} entries`;
    list(result);
  }

  /** @param {import('../api/types.js').AuditResult} result */
  function list(result) {
    feed.reset();
    if (!result.rows.length) {
      feed.list.appendChild(ui.Empty({ text: 'No entries match these filters.', action: ui.Cli({ text: 'zaslon audit --since 7d' }) }));
      return;
    }
    let day = '';
    for (const e of result.rows) {
      const label = formatDay(e.ts, clock().now());
      if (label !== day) { day = label; feed.dayhead(label); }
      feed.append(entryRow(e, { onOpen: ctx.openEntry, day: true }));
    }
    if (result.total > result.rows.length) feed.more(`Show more (${formatCount(result.total - result.rows.length)})`, () => { state.shown += PAGE_SIZE; void load(); });
  }

  void load();
  const toolbar = ui.Stack({ dir: 'row', gap: 'sm', children: [search, range, exporter, ui.Spacer(), count] });
  const main = ui.Stack({ gap: 'xs', children: [toolbar, chips.el, bars.el, feed.el] });
  return {
    el: ui.Stack({ dir: 'aside', gap: 'lg', children: [facets.el, main] }),
    focusSearch: () => search.focus(),
    destroy: () => clock().clearTimeout(typing),
  };
}
