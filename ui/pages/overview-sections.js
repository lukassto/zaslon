/** The four quiet sections below the Needs-you stack. */
import { frag } from '../lib/dom.js';
import { formatCount } from '../lib/format.js';
import { BY_LABELS } from '../components/explain/index.js';
import { ui } from '../index.js';

const STORAGE_KEY = 'zaslon-ui-sections';
const DECIDED_TOP = 3;

/** @param {string | null} raw @returns {Record<string, boolean>} */
function readOpen(raw) {
  try {
    const v = JSON.parse(raw ?? '{}');
    return v && typeof v === 'object' ? v : {};
  } catch {
    return {};
  }
}

/**
 * @param {{ ctx: import('../app/context.js').AppContext, overview: import('../api/types.js').Overview }} o
 * @param {{ rings: { destroy: () => void }[] }} own
 */
function todayBody({ ctx, overview }, own) {
  const { day, releases } = overview;
  const next = [...releases].sort((a, b) => a.expiresAt - b.expiresAt)[0];
  const ring = next ? ui.Ring({ createdAt: next.createdAt, expiresAt: next.expiresAt }) : null;
  if (ring) own.rings.push(ring);
  const verdicts = /** @type {const} */ (['allow', 'ask', 'deny']).map((v) => frag([ui.Chip({ verdict: v }), ` ${formatCount(day[v])}`]));
  return ui.Stats({
    items: [...verdicts, frag([`releases ${releases.length}`, ring ? [' next ends ', ring.el] : null]), frag([`tainted ${overview.taintedLive}`]), frag([`hook p50 ${overview.hookP50Ms} ms`])],
    by: ui.Breakdown({ title: 'Decided by, last 24 h', unit: 'decisions', topN: DECIDED_TOP, rows: overview.decidedBy.map((d) => ({ key: d.key, label: BY_LABELS[d.key] ?? d.key, count: d.count })), onSelect: (key) => ctx.go('activity', { by: key }) }),
  });
}

/** @param {import('../api/types.js').Overview} overview @param {{ rings: { destroy: () => void }[] }} own */
function releasesBody(overview, own) {
  if (!overview.releases.length) return ui.Text({ text: 'No active releases.', tone: 'note' });
  const rows = [...overview.releases].sort((a, b) => a.expiresAt - b.expiresAt).map((r) => {
    const ring = ui.Ring({ createdAt: r.createdAt, expiresAt: r.expiresAt });
    own.rings.push(ring);
    return ui.Stack({ dir: 'row', gap: 'md', children: [ring.el, ui.Text({ text: r.title, mono: true })] });
  });
  return ui.Stack({ gap: 'sm', children: rows });
}

/** @param {import('../api/types.js').Overview} overview */
function healthBody(overview) {
  const notices = overview.checks.filter((c) => c.status !== 'pass');
  return ui.Stack({ gap: 'sm', children: [...notices.map((c) => ui.Checkrow({ status: c.status, title: c.title, detail: c.detail })), ui.Link({ label: 'Open Health', href: '#/health' })] });
}

/**
 * @param {{ ctx: import('../app/context.js').AppContext, overview: import('../api/types.js').Overview, live: { el: HTMLElement, summary: string }, storage: import('../app/context.js').AppContext['storage'] }} o
 * @returns {{ el: HTMLElement, destroy: () => void }}
 */
export function secondarySections({ ctx, overview, live, storage }) {
  const own = { rings: /** @type {{ destroy: () => void }[]} */ ([]) };
  const open = readOpen(storage.get(STORAGE_KEY));
  const total = overview.day.allow + overview.day.ask + overview.day.deny;
  const notices = overview.checks.filter((c) => c.status !== 'pass').length;
  /** @param {string} id @param {{ title: string, summary: string, body: Node, open: boolean }} o */
  const section = (id, o) => ui.Section({ ...o, open: id in open ? Boolean(open[id]) : o.open, onToggle: (on) => { open[id] = on; storage.set(STORAGE_KEY, JSON.stringify(open)); } }).el;
  const el = ui.Stack({ gap: 'xs', children: [
    section('today', { title: 'Today', summary: `${total} decisions in 24 h`, body: todayBody({ ctx, overview }, own), open: true }),
    section('live', { title: 'Live decisions', summary: live.summary, body: live.el, open: false }),
    section('releases', { title: 'Running releases', summary: `${overview.releases.length} active`, body: releasesBody(overview, own), open: false }),
    section('health', { title: 'Health', summary: notices ? `${notices} notice${notices > 1 ? 's' : ''}` : 'all good', body: healthBody(overview), open: false }),
  ] });
  return { el, destroy: () => own.rings.forEach((r) => r.destroy()) };
}
