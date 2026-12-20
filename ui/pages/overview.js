/**
 * Overview: what needs a person first (one card at a time, or a calm line), then four numbers, one chart of the last
 * 24 hours and the five newest decisions. The page has no primary action of its own: the card in the queue has it.
 * What other pages own (who decided, top stops, running releases, the health notice) is on those pages.
 */
import { clock } from '../lib/clock.js';
import { formatCount, formatHm } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { ui } from '../index.js';
import { NEED_PAGE } from '../api/need-text.js';
import { createLiveFeed } from './live-feed.js';
import { histogram } from './activity-model.js';

const RECENT_LIMIT = 5;
const DAY_MS = 86400000;
const HOUR_MS = 3600000;
const HOURS = 24;
const P_DIGITS = 1;
/** The page is read, not skimmed, once it is scrolled this far: new decisions then wait behind a button. */
const READING_SCROLL = 120;
/** Deciders that mean a person answered. */
const BY_PERSON = Object.freeze(['human_yes', 'human_no']);

/**
 * @param {import('../api/types.js').Overview} overview
 * @param {import('../api/types.js').Health} health
 * @param {number} rulesHit How many different rules denied something in the last 24 hours.
 * @returns {import('../components/statrow/statrow.js').StatProps[]}
 */
function statsOf(overview, health, rulesHit) {
  const { totals, breakdowns } = overview;
  const byPerson = breakdowns.decided_by.buckets.filter((b) => BY_PERSON.includes(b.key)).reduce((sum, b) => sum + b.count, 0);
  const { p50_ms: p50, p95_ms: p95 } = health.latency;
  return [
    { value: formatCount(totals.calls), label: t('overview.stat.decisions'), cap: t('overview.stat.allowed', { n: formatCount(totals.allow) }) },
    { value: formatCount(totals.ask), label: t('overview.stat.asks'), cap: t('overview.stat.answered', { n: formatCount(byPerson) }) },
    { value: formatCount(totals.deny), label: t('overview.stat.denies'), cap: t('overview.stat.rules', { n: rulesHit }) },
    p50 === null ? { value: '-', label: t('overview.stat.hook') } : { value: p50.toFixed(P_DIGITS), unit: t('overview.stat.ms'), label: t('overview.stat.hook'), cap: p95 === null ? undefined : t('overview.stat.p95', { ms: p95.toFixed(P_DIGITS) }) },
  ];
}

/**
 * @param {import('../api/types.js').AuditResult['series']} series
 * @returns {{ bars: ReturnType<typeof histogram>['bars'], labels: [string, string, string] }} The bars of the 24 hours and the clock times under them.
 */
function chartOf(series) {
  const now = clock().now();
  const { bars } = histogram(series, now, DAY_MS);
  const current = Math.floor(now / HOUR_MS) * HOUR_MS;
  return { bars, labels: [formatHm(current - (HOURS - 1) * HOUR_MS), formatHm(current - (HOURS / 2 - 1) * HOUR_MS), t('activity.axis.now')] };
}

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {Promise<import('../app/context.js').PageInstance>}
 */
export async function render(ctx) {
  const { api, needs, guard } = ctx;
  const [overview, health, day, denied] = await Promise.all([api.overview(1), api.health(), api.audit({ rangeMs: DAY_MS, limit: 1 }), api.audit({ rangeMs: DAY_MS, filters: { verdict: ['deny'] }, limit: 1 })]);
  const subjectOf = (/** @type {{ id: string }} */ item) => needs.subjectOf(item.id);
  const stack = ui.NeedStack({
    getItems: () => needs.items(),
    empty: t('overview.empty'),
    notify: (message, options) => ctx.toast(message, options),
    onOpen: (item) => { const n = needs.get(item.id); if (n) ctx.go(NEED_PAGE[n.kind]); },
    confirm: (item) => guard.ask({ title: t('overview.approve.title', { title: item.title }), lines: [item.approve, t('overview.approve.undo'), t('overview.approve.recorded')], loosens: item.loosens ?? undefined, never: item.loosens ? t('overview.approve.never') : undefined, cta: t('overview.approve.cta') }),
    onDetails: (item) => { const s = subjectOf(item); if (s) ctx.openEntry(s); },
    onConsole: (item) => { const s = subjectOf(item); if (s) ctx.showInConsole(s); },
  });
  const chart = chartOf(day.series);
  const bars = ui.Hourbars({ labels: chart.labels, variant: 'stack' });
  bars.update(chart.bars);
  /** @type {HTMLElement | null} */ let root = null;
  const live = createLiveFeed({ api, onOpen: ctx.openEntry, limit: RECENT_LIMIT, isReading: () => (root?.closest('.z-shell__view')?.scrollTop ?? 0) > READING_SCROLL, onAll: () => ctx.go('activity') });
  const stop = needs.subscribe(() => stack.sync());
  const el = ui.Stack({ gap: 'xl', children: [
    stack.el,
    ui.StatRow({ items: statsOf(overview, health, Object.keys(denied.facets.rule ?? {}).filter(Boolean).length) }),
    ui.Stack({ gap: 'sm', children: [ui.Heading({ text: t('overview.chart.title'), variant: 'section', action: bars.legend }), bars.el] }),
    ui.Stack({ gap: 'sm', children: [ui.Heading({ text: t('overview.recent.title'), variant: 'section', action: live.tail }), live.el] }),
  ] });
  root = el;
  return {
    el,
    handleKey: (key) => key.toLowerCase() !== 'c' && stack.handleKey(key),
    consoleSubject: () => { const front = stack.front(); return front ? subjectOf(front) : null; },
    destroy() {
      stop();
      stack.destroy();
      live.destroy();
    },
  };
}
