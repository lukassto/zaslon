/** The detail of one session: who and where, taint, the release that covers it, and its latest calls. */
import { formatAbs, shortSession } from '../lib/format.js';
import { hostLabel } from '../lib/audit.js';
import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { entryRow } from '../app/entryrow.js';
import { releaseSession } from './release-session.js';
import { clearCommand, reasonOf } from './taint-text.js';

const RELEASE_HOURS = 1;
const TOOLS_SHOWN = 3;

/**
 * @param {import('../api/types.js').Session} s
 * @param {import('../api/types.js').SessionDetail['tools']} tools
 * @param {import('../lib/dom.js').Child} release
 * @returns {[string, import('../lib/dom.js').Child][]}
 */
function factRows(s, tools, release) {
  const { calls, asks, denies } = s.stats;
  return [
    [t('sessions.fact.agent'), s.hosts.map(hostLabel).join(', ') || t('sessions.unknown')],
    [t('sessions.fact.directory'), ui.Text({ text: s.projects.join(', ') || t('common.none'), mono: true })],
    [t('sessions.fact.started'), formatAbs(s.first)],
    [t('sessions.fact.last_call'), formatAbs(s.last)],
    [t('sessions.fact.calls'), ui.Text({ text: t('sessions.calls_value', { calls, asks, denies }), num: true })],
    [t('sessions.fact.tools'), tools.slice(0, TOOLS_SHOWN).map((x) => `${x.tool} ${x.count}`).join(', ') || t('common.none')],
    [t('sessions.fact.taint'), s.tainted ? t('sessions.tainted') : t('sessions.clean')],
    [t('sessions.fact.release'), release],
  ];
}

/** @param {import('../api/types.js').Session} s @returns {HTMLElement} The short id and whether the session is running. */
const titleRow = (s) => ui.Stack({ dir: 'row', gap: 'md', children: [ui.Text({ text: `s-${shortSession(s.id)}`, mono: true, as: 'h3' }), s.live ? ui.Stack({ dir: 'row', gap: 'xs', children: [ui.LiveDot(), ui.Text({ text: t('sessions.live'), tone: 'ok' })] }) : ui.Text({ text: t('sessions.ended'), tone: 'note' })] });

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
 * The status of an untrusted session: why, and the button that releases it.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {string} id
 * @param {{ sources: { kind: string, ref: string }[] }} taint
 * @param {() => unknown} refresh
 */
const taintCard = (ctx, id, taint, refresh) => ui.Notice({ tone: 'warn', title: t('sessions.taint.title'), body: ui.Stack({ gap: 'sm', children: [
  ui.Text({ text: t('sessions.taint.body', { reason: reasonOf(taint.sources) }), as: 'p' }),
  ui.Button({ label: t('sessions.taint.release'), variant: 'primary', size: 'sm', write: true, onClick: () => void releaseSession(ctx, id, async () => void (await refresh())) }),
] }) });

/**
 * The scoped release button, off while the session is untrusted because releases do not apply to it, and the command that clears the taint.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {import('../api/types.js').Session} s
 */
const releaseRow = (ctx, s) => ui.Stack({ dir: 'row', gap: 'sm', children: [
  ui.Button({ label: t('sessions.release_button', { hours: RELEASE_HOURS }), variant: 'primary', write: true, disabled: !s.live || s.tainted, onClick: () => ctx.go('approvals', { release: 'session', session: s.id }) }),
  s.tainted ? ui.Cli({ text: clearCommand(s.id), onCopy: ctx.copy }) : null,
] });

/**
 * @param {import('../api/types.js').SessionDetail} detail
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ rings: { destroy: () => void }[] }} own Rings that the page must stop when it goes.
 * @param {{ taint?: { sources: { kind: string, ref: string }[] } | null, refresh?: () => unknown }} [extra] The taint state that can be released, and what to run after a release.
 * @returns {HTMLElement}
 */
export function sessionDetail({ session: s, release, recent, tools }, ctx, own, { taint = null, refresh = () => {} } = {}) {
  const rows = factRows(s, tools, releaseCell(release, own));
  const list = ui.Feed({ variant: 'mini' });
  for (const e of recent) list.append(entryRow(e, { onOpen: ctx.openEntry }));
  return ui.Stack({ gap: 'sm', children: [
    titleRow(s),
    taint ? taintCard(ctx, s.id, taint, refresh) : null,
    ui.Facts({ rows }),
    releaseRow(ctx, s),
    s.tainted ? ui.Text({ text: t('sessions.release_blocked'), tone: 'note', as: 'p' }) : null,
    ui.Heading({ text: t('sessions.recent') }),
    list.el,
  ] });
}
