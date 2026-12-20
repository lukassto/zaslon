/**
 * The page of one session (`#/sessions?session=ID`): its lane, the facts, the taint and, for a tainted session, what it
 * did since. "Release session" is the one primary action of the page, and only a tainted session has it.
 */
import { formatAbs, shortSession } from '../lib/format.js';
import { hostLabel, projectName } from '../lib/audit.js';
import { homePath } from '../lib/format.js';
import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { entryRow } from '../app/entryrow.js';
import { releaseSession } from './release-session.js';
import { clearCommand, reasonOf } from './taint-text.js';
import { LANE_RANGES, DEFAULT_LANE_RANGE } from './sessions-lanes.js';

const RELEASE_HOURS = 1;
const TOOLS_SHOWN = 3;
/** Calls listed under "Since the taint"; the audit page has the rest. */
const SINCE_LIMIT = 50;
const FORTNIGHT_MS = 14 * 86400000;

/**
 * @param {import('../api/types.js').SessionDetail} d
 * @param {import('../lib/dom.js').Child} release
 * @returns {[string, import('../lib/dom.js').Child][]}
 */
function factRows({ session: s, tools }, release) {
  const { calls, asks, denies } = s.stats;
  return [
    [t('sessions.fact.status'), s.live ? t('sessions.live') : t('sessions.ended')],
    [t('sessions.fact.started'), formatAbs(s.first)],
    [t('sessions.fact.last_call'), formatAbs(s.last)],
    [t('sessions.fact.calls'), ui.Text({ text: t('sessions.calls_value', { calls, asks, denies }), num: true })],
    [t('sessions.fact.tools'), tools.slice(0, TOOLS_SHOWN).map((x) => `${x.tool} ${x.count}`).join(', ') || t('common.none')],
    [t('sessions.fact.release'), release],
  ];
}

/**
 * The release that covers the session with its countdown, or none.
 * @param {import('../api/types.js').SessionDetail['release']} release
 * @param {{ rings: { destroy: () => void }[] }} own
 * @returns {import('../lib/dom.js').Child}
 */
function releaseCell(release, own) {
  if (!release) return t('common.none');
  const ring = ui.Ring({ createdAt: release.createdAt, expiresAt: release.expiresAt });
  own.rings.push(ring);
  return [`${release.id} ${release.title} `, ring.el];
}

/**
 * The taint of the session in words: why, what it changes, and the command that does what the button does.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {import('../api/types.js').Session} s
 * @param {{ sources: { kind: string, ref: string }[] } | null} taint
 */
function taintCard(ctx, s, taint) {
  if (!s.tainted) return ui.Notice({ tone: 'ok', title: t('sessions.clean'), body: t('sessions.clean.body') });
  return ui.Notice({ tone: 'warn', title: t('sessions.taint.title'), body: ui.Stack({ gap: 'sm', children: [
    ui.Text({ text: taint ? t('sessions.taint.body', { reason: reasonOf(taint.sources) }) : t('sessions.tainted'), as: 'p' }),
    ui.Text({ text: t('sessions.release_blocked'), tone: 'note', as: 'p' }),
    ui.Cli({ text: clearCommand(s.id), onCopy: ctx.copy }),
  ] }) });
}

/**
 * What the session did since it was tainted, newest first, or its latest calls when it is clean.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {import('../api/types.js').SessionDetail} d
 * @returns {Promise<HTMLElement>}
 */
async function callsSection(ctx, { session: s, recent }) {
  const since = s.taintAt;
  const rows = since === null
    ? recent
    : await ctx.api.audit({ rangeMs: FORTNIGHT_MS, filters: { session: [s.id] }, limit: SINCE_LIMIT }).then((r) => r.rows.filter((e) => e.ts >= since), () => recent.filter((e) => e.ts >= since));
  const title = since === null ? t('sessions.recent') : t('sessions.since_taint');
  const feed = ui.Feed({ variant: 'mini' });
  for (const e of rows) feed.append(entryRow(e, { onOpen: ctx.openEntry, pip: true }));
  return ui.Stack({ gap: 'sm', children: [ui.Heading({ text: title, variant: 'section', hint: since !== null && rows.length ? formatAbs(since) : undefined }), rows.length ? feed.el : ui.Empty({ text: since === null ? t('sessions.recent_none') : t('sessions.since_taint_none') })] });
}

/**
 * The one lane of the session, with the range choice of the lanes on the list page.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {string} id
 */
function laneOf(ctx, id) {
  let range = DEFAULT_LANE_RANGE;
  const lanes = ui.Lanes({ ranges: LANE_RANGES(), range, onRange: (next) => { range = next; void load(); }, onSelect: () => {}, onTick: (entryId) => void ctx.api.explain(entryId).then((ex) => ex && ctx.openEntry(ex.entry)) });
  async function load() {
    const mine = (await ctx.api.lanes(range)).filter((l) => l.session.id === id);
    lanes.update(mine, range);
  }
  void load();
  return lanes.el;
}

/** @param {import('../app/context.js').AppContext} ctx @param {string} id @returns {Promise<import('../api/types.js').SessionDetail | null>} */
const detailOf = (ctx, id) => ctx.api.sessionDetail(id);

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @param {string} id
 * @returns {Promise<import('../app/context.js').PageInstance>}
 */
export async function renderSessionDetail(ctx, id) {
  const own = { rings: /** @type {{ destroy: () => void }[]} */ ([]) };
  const page = ui.Stack({ gap: 'lg', children: [] });
  const crumb = ui.Link({ label: t('sessions.title'), href: '#/sessions' });

  async function load() {
    const [d, taint] = await Promise.all([detailOf(ctx, id), taintOf(ctx, id)]);
    for (const r of own.rings.splice(0)) r.destroy();
    if (!d) {
      ctx.setHeader({ crumb, title: `s-${shortSession(id)}`, sub: t('sessions.gone') });
      page.replaceChildren(ui.Empty({ text: t('sessions.gone'), action: ui.Link({ label: t('sessions.all'), href: '#/sessions' }) }));
      return;
    }
    const s = d.session;
    const release = s.tainted && taint
      ? ui.Button({ label: t('sessions.taint.release'), variant: 'primary', write: true, onClick: () => void releaseSession(ctx, s.id, load) })
      : undefined;
    const timed = s.tainted ? [] : [ui.Button({ label: t('sessions.release_button', { hours: RELEASE_HOURS }), variant: 'ghost', write: true, disabled: !s.live, onClick: () => ctx.go('approvals', { release: 'session', session: s.id }) })];
    const dir = s.projects[0] ? homePath(s.projects[0]) : projectName(s.projects[0]);
    ctx.setHeader({ crumb, title: `s-${shortSession(s.id)}`, sub: t('sessions.sub', { agent: hostLabel(s.hosts[0]) || t('sessions.unknown'), dir: dir || t('common.none') }), primary: release, secondary: timed });
    page.replaceChildren(
      laneOf(ctx, id),
      ui.Stack({ dir: 'split', gap: 'lg', children: [
        ui.Stack({ gap: 'sm', children: [ui.Heading({ text: t('sessions.summary'), variant: 'section' }), ui.Facts({ rows: factRows(d, releaseCell(d.release, own)) })] }),
        ui.Stack({ gap: 'sm', children: [ui.Heading({ text: t('sessions.fact.taint'), variant: 'section' }), taintCard(ctx, s, taint)] }),
      ] }),
      await callsSection(ctx, d),
    );
  }
  await load();
  return { el: page, destroy: () => own.rings.forEach((r) => r.destroy()) };
}

/**
 * The taint state of a session that can still be released, or null; a failed read leaves the page as it was.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {string} id
 */
async function taintOf(ctx, id) {
  try {
    const { items } = await ctx.admin.taintedSessions();
    return items.find((/** @type {any} */ x) => x.id === id) ?? null;
  } catch {
    return null;
  }
}
