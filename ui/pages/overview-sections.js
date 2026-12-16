/** The four quiet sections below the Needs-you stack. */
import { frag, h } from '../lib/dom.js';
import { formatCount } from '../lib/format.js';
import { releaseOf, runningRelease } from '../api/contract.js';
import { t } from '../lib/i18n.js';
import { ui } from '../index.js';
import { decidedByLabel } from './activity-labels.js';
import { richText } from './rich-text.js';

const STORAGE_KEY = 'zaslon-ui-sections';
const DECIDED_TOP = 3;
const P50_DIGITS = 1;
const TOP_STOPS = 3;

/** @typedef {{ overview: import('../api/types.js').Overview, approvals: readonly import('../api/types.js').WireApproval[], health: import('../api/types.js').Health, stops: Record<string, number> }} OverviewData */

/** @param {string | null} raw @returns {Record<string, boolean>} */
function readOpen(raw) {
  try {
    const v = JSON.parse(raw ?? '{}');
    return v && typeof v === 'object' ? v : {};
  } catch {
    return {};
  }
}

/** @param {OverviewData} data */
const running = ({ approvals }) => approvals.filter(runningRelease).map(releaseOf).sort((a, b) => a.expiresAt - b.expiresAt);

/**
 * @param {number} count Releases that are running.
 * @param {{ el: Node } | null} ring The countdown of the next one to end.
 */
function releasesStat(count, ring) {
  return hinted(ring ? richText('overview.today.releases_next', { n: count }, { ring: ring.el }) : frag([t('overview.today.releases', { n: count })]), t('overview.today.releases_hint'));
}

/**
 * A fact of the Today line with a tooltip that says what the word means: "release" and "taint" are terms of the guard.
 * @param {Node} content
 * @param {string} hint
 * @returns {HTMLSpanElement}
 */
const hinted = (content, hint) => h('span', { attrs: { title: hint } }, content);

/**
 * @param {{ ctx: import('../app/context.js').AppContext, data: OverviewData }} o
 * @param {{ rings: { destroy: () => void }[] }} own
 */
function todayBody({ ctx, data }, own) {
  const { totals, breakdowns, tainted_sessions: tainted } = data.overview;
  const [next] = running(data);
  const ring = next ? ui.Ring({ createdAt: next.createdAt, expiresAt: next.expiresAt }) : null;
  if (ring) own.rings.push(ring);
  const verdicts = /** @type {const} */ (['allow', 'ask', 'deny']).map((v) => frag([ui.Chip({ verdict: v }), ` ${formatCount(totals[v])}`]));
  const p50 = data.health.latency.p50_ms;
  const rows = breakdowns.decided_by.buckets.map((b) => ({ key: b.key, label: b.other ? t('overview.today.other') : (decidedByLabel(b.key) ?? b.key), count: b.count, other: b.other }));
  const stats = ui.Stats({
    items: [...verdicts, releasesStat(running(data).length, ring), hinted(frag([t('overview.today.tainted', { n: tainted })]), t('overview.today.tainted_hint')), ...(p50 === null ? [] : [frag([t('overview.today.hook_p50', { ms: p50.toFixed(P50_DIGITS) })])])],
    by: ui.Breakdown({ title: t('overview.today.decided_by'), unit: t('overview.today.decisions_unit'), topN: DECIDED_TOP, rows, onSelect: (key) => ctx.go('activity', rows.find((r) => r.key === key)?.other ? {} : { decided_by: key }) }),
  });
  const stops = topStops(ctx, data);
  return stops ? ui.Stack({ gap: 'sm', children: [stats, stops] }) : stats;
}

/**
 * The reasons behind the denies of the last 24 h, each linking to Activity filtered to that rule. Nothing when nothing was denied.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {OverviewData} data
 * @returns {HTMLElement | null}
 */
function topStops(ctx, data) {
  const top = Object.entries(data.stops).filter(([rule]) => rule).sort((a, b) => b[1] - a[1]).slice(0, TOP_STOPS);
  if (!top.length) return null;
  // The rules wrap among themselves; "All denies" keeps the right edge of the row instead of dropping to a line of its own.
  const rules = ui.Stack({ dir: 'row', gap: 'sm', children: [
    ui.Text({ text: t('overview.stops.title'), tone: 'dim' }),
    ...top.map(([rule, n]) => ui.Link({ label: `${rule} ${formatCount(n)}`, onClick: () => ctx.go('activity', { verdict: 'deny', rule }) })),
  ] });
  return ui.Stack({ dir: 'row', gap: 'sm', justify: 'between', children: [rules, ui.Link({ label: t('overview.stops.all', { n: data.overview.totals.deny }), onClick: () => ctx.go('activity', { verdict: 'deny' }) })] });
}

/** @param {OverviewData} data @param {{ rings: { destroy: () => void }[] }} own */
function releasesBody(data, own) {
  const list = running(data);
  if (!list.length) return ui.Text({ text: t('overview.releases.none'), tone: 'note' });
  const rows = list.map((r) => {
    const ring = ui.Ring({ createdAt: r.createdAt, expiresAt: r.expiresAt });
    own.rings.push(ring);
    return ui.Stack({ dir: 'row', gap: 'md', children: [ring.el, ui.Text({ text: r.title, mono: true })] });
  });
  return ui.Stack({ gap: 'sm', children: rows });
}

/** @param {OverviewData} data */
function healthBody({ health }) {
  const notices = health.checks.filter((c) => c.status !== 'ok');
  return ui.Stack({ gap: 'sm', children: [...notices.map((c) => ui.Checkrow({ status: c.status === 'ok' ? 'pass' : c.status, title: c.id, detail: c.message, actions: c.fix ? [ui.Cli({ text: c.fix })] : [] })), ui.Link({ label: t('overview.health.open'), href: '#/health' })] });
}

/**
 * @param {{ ctx: import('../app/context.js').AppContext, data: OverviewData, live: { el: HTMLElement, summary: string }, storage: import('../app/context.js').AppContext['storage'] }} o
 * @returns {{ el: HTMLElement, destroy: () => void }}
 */
export function secondarySections({ ctx, data, live, storage }) {
  const own = { rings: /** @type {{ destroy: () => void }[]} */ ([]) };
  const open = readOpen(storage.get(STORAGE_KEY));
  const total = data.overview.totals.calls;
  const notices = data.health.checks.filter((c) => c.status !== 'ok').length;
  /** @param {string} id @param {{ title: string, summary: string, body: Node, open: boolean }} o */
  const section = (id, o) => ui.Section({ ...o, open: id in open ? Boolean(open[id]) : o.open, onToggle: (on) => { open[id] = on; storage.set(STORAGE_KEY, JSON.stringify(open)); } }).el;
  const el = ui.Stack({ gap: 'xs', children: [
    section('today', { title: t('overview.section.today'), summary: t('overview.section.today_summary', { n: total }), body: todayBody({ ctx, data }, own), open: true }),
    section('live', { title: t('overview.section.live'), summary: live.summary, body: live.el, open: false }),
    section('releases', { title: t('overview.section.releases'), summary: t('overview.section.releases_summary', { n: running(data).length }), body: releasesBody(data, own), open: false }),
    section('health', { title: t('overview.section.health'), summary: t('overview.section.health_summary', { n: notices }), body: healthBody(data), open: false }),
  ] });
  return { el, destroy: () => own.rings.forEach((r) => r.destroy()) };
}
