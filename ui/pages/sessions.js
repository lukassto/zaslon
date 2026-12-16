/** Sessions and taint: one lane per session over time, a list to pick from, and the detail of the picked one. */
import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { sessionDetail } from './session-detail.js';
import { createPager } from './activity-pager.js';
import { createAutoLoad, footOf } from './pager-foot.js';
import { AUTO_LOAD_CAP } from './activity-model.js';

const HOUR_MS = 3600000;
/** A function, not a constant: the labels follow the active language. */
const laneRanges = () => [
  { value: 6 * HOUR_MS, label: t('sessions.range.hours', { n: 6 }) },
  { value: 24 * HOUR_MS, label: t('sessions.range.hours', { n: 24 }) },
  { value: 168 * HOUR_MS, label: t('sessions.range.days', { n: 7 }) },
];
const DEFAULT_RANGE = 24 * HOUR_MS;
/** Sessions per request; the list loads the next page while the reader nears its end. */
const PAGE_SIZE = 25;

/** The words below the list: they name sessions. A function, so they follow the language. */
const footWords = () => ({
  cap: (/** @type {number} */ n) => t('sessions.cap.note', { n }),
  capMore: t('sessions.cap.more'),
  more: (/** @type {number} */ n) => t('sessions.show_more', { n }),
  end: (/** @type {number} */ n) => t('sessions.end', { n }),
});

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ autoLoadCap?: number, pageSize?: number }} [options] The session count after which loading needs a click, and the page length; tests lower them.
 * @returns {Promise<import('../app/context.js').PageInstance>}
 */
export async function render(ctx, { autoLoadCap = AUTO_LOAD_CAP, pageSize = PAGE_SIZE } = {}) {
  const own = { rings: /** @type {{ destroy: () => void }[]} */ ([]) };
  let range = DEFAULT_RANGE;
  let serial = 0;
  let selected = /** @type {string | null} */ (null);
  const detail = ui.Stack({ children: [] });
  const list = ui.SessionList({ onSelect: (id) => void select(id) });
  const lanes = ui.Lanes({
    ranges: laneRanges(), range, onRange: (next) => { range = next; void loadLanes(); },
    onSelect: (id) => void select(id),
    onTick: (id) => void ctx.api.explain(id).then((ex) => ex && ctx.openEntry(ex.entry)),
  });

  async function loadLanes() {
    lanes.update(await ctx.api.lanes(range), range);
  }

  /** A session that left the audit: say so and offer the newest one instead of an empty pane. */
  function gone() {
    const newest = pager.state.rows[0]?.id;
    return ui.Empty({ text: t('sessions.gone'), action: newest ? ui.Link({ label: t('sessions.gone_back'), onClick: () => void select(newest) }) : undefined });
  }

  /** @param {string} id */
  async function select(id) {
    const mine = ++serial;
    selected = id;
    list.select(id);
    const d = await ctx.api.sessionDetail(id);
    if (mine !== serial) return;
    own.rings.forEach((r) => r.destroy());
    own.rings.length = 0;
    detail.replaceChildren(...(d ? [sessionDetail(d, ctx, own)] : [gone()]));
  }

  const foot = ui.Stack({ children: [] });
  const pager = createPager({
    fetchPage: (cursor) => ctx.api.sessionsPage({ cursor, limit: pageSize }),
    onChange: (state, result) => {
      if (result) list.update(state.rows, selected);
      foot.replaceChildren(...[footOf(state, { observed: auto.observed, cap: autoLoadCap, more: () => void pager.more(), retry: () => void pager.retry() }, footWords())].filter((n) => n !== null));
      auto.refresh();
    },
  });
  const auto = createAutoLoad({ pager, cap: autoLoadCap });
  auto.watch(foot);
  await pager.reset();
  const first = ctx.params.session ?? pager.state.rows[0]?.id;
  selected = first ?? null;
  list.update(pager.state.rows, selected);
  if (first) await select(first);
  await loadLanes();
  return {
    el: ui.Stack({ children: [
      ui.Card({ title: t('sessions.lanes'), body: lanes.el }),
      ui.Stack({ dir: 'duo', children: [ui.Card({ title: t('sessions.title'), body: ui.Stack({ children: [list.el, foot] }) }), ui.Card({ title: t('sessions.detail'), body: detail })] }),
    ] }),
    destroy: () => { pager.dispose(); auto.dispose(); own.rings.forEach((r) => r.destroy()); },
  };
}
