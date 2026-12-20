/**
 * The folded summary under the chart: who decided, and which rules stopped the most. It is folded by default so the
 * log itself is on screen at a laptop height, and it stays as the reader left it.
 */
import { formatCount } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { ui } from '../index.js';
import { decidedByLabel } from './activity-labels.js';

const STORAGE_KEY = 'zaslon-ui-activity-summary';
const DECIDED_TOP = 4;
const STOPS_SHOWN = 5;
const OPEN = '1';

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ onDecidedBy: (value: string) => void, onStop: (rule: string | null) => void }} on `onStop` gets a rule, or null for "All denies".
 */
export function createSummary(ctx, { onDecidedBy, onStop }) {
  const decided = ui.Stack({ children: [] });
  const stops = ui.Stack({ gap: 'sm', children: [] });
  let serial = 0;
  const section = ui.Section({
    title: t('activity.summary.title'),
    summary: t('activity.summary.hint'),
    body: ui.Stack({ dir: 'split', gap: 'lg', children: [decided, stops] }),
    open: ctx.storage.get(STORAGE_KEY) === OPEN,
    onToggle: (open) => ctx.storage.set(STORAGE_KEY, open ? OPEN : ''),
  });
  return {
    el: section.el,
    /** @param {Record<string, number>} counts The decided-by facet of the first page of the list. */
    paintDecided(counts) {
      const rows = Object.entries(counts).filter(([key]) => key).map(([key, count]) => ({ key, label: decidedByLabel(key) ?? key, count }));
      decided.replaceChildren(ui.Breakdown({ title: t('activity.decided_by.title'), unit: t('activity.decided_by.unit'), topN: DECIDED_TOP, rows, onSelect: onDecidedBy }));
    },
    /** @param {number} rangeMs The rules behind the denies of the range, like the Overview shows them for a day. */
    async paintStops(rangeMs) {
      const mine = ++serial;
      const result = await ctx.api.audit({ rangeMs, limit: 1, filters: { verdict: ['deny'] } }).catch(() => null);
      if (mine !== serial) return;
      const top = Object.entries(result?.facets.rule ?? {}).filter(([rule]) => rule).sort((a, b) => b[1] - a[1]).slice(0, STOPS_SHOWN);
      stops.replaceChildren(
        ui.Heading({ text: t('activity.stops.title') }),
        ...(top.length ? top.map(([rule, n]) => ui.Stack({ dir: 'row', justify: 'between', gap: 'sm', children: [ui.Link({ label: rule, onClick: () => onStop(rule) }), ui.Text({ text: formatCount(n), num: true, tone: 'dim' })] })) : [ui.Text({ text: t('activity.stops.none'), tone: 'dim' })]),
        ui.Link({ label: t('activity.stops.all', { n: result?.total ?? 0 }), onClick: () => onStop(null) }),
      );
    },
  };
}
