/** Sessions and taint: one lane per session over time, a list to pick from, and the detail of the picked one. */
import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { sessionDetail } from './session-detail.js';

const HOUR_MS = 3600000;
/** A function, not a constant: the labels follow the active language. */
const laneRanges = () => [
  { value: 6 * HOUR_MS, label: t('sessions.range.hours', { n: 6 }) },
  { value: 24 * HOUR_MS, label: t('sessions.range.hours', { n: 24 }) },
  { value: 168 * HOUR_MS, label: t('sessions.range.days', { n: 7 }) },
];
const DEFAULT_RANGE = 24 * HOUR_MS;

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {Promise<import('../app/context.js').PageInstance>}
 */
export async function render(ctx) {
  const own = { rings: /** @type {{ destroy: () => void }[]} */ ([]) };
  const sessions = await ctx.api.sessions();
  let range = DEFAULT_RANGE;
  let serial = 0;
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

  /** @param {string} id */
  async function select(id) {
    const mine = ++serial;
    list.select(id);
    const d = await ctx.api.sessionDetail(id);
    if (mine !== serial) return;
    own.rings.forEach((r) => r.destroy());
    own.rings.length = 0;
    detail.replaceChildren(...(d ? [sessionDetail(d, ctx, own)] : [ui.Empty({ text: t('sessions.gone') })]));
  }

  const first = sessions.find((s) => s.id === ctx.params.session)?.id ?? sessions[0]?.id;
  list.update(sessions, first ?? null);
  if (first) await select(first);
  await loadLanes();
  return {
    el: ui.Stack({ children: [
      ui.Card({ title: t('sessions.lanes'), body: lanes.el }),
      ui.Stack({ dir: 'duo', children: [ui.Card({ title: t('sessions.title'), body: list.el }), ui.Card({ title: t('sessions.detail'), body: detail })] }),
    ] }),
    destroy: () => own.rings.forEach((r) => r.destroy()),
  };
}
