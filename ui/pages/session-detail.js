/** The detail of one session: who and where, taint, the release that covers it, and its latest calls. */
import { formatAbs, shortSession } from '../lib/format.js';
import { hostLabel } from '../lib/audit.js';
import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { entryRow } from '../app/entryrow.js';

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

/**
 * @param {import('../api/types.js').SessionDetail} detail
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ rings: { destroy: () => void }[] }} own Rings that the page must stop when it goes.
 * @returns {HTMLElement}
 */
export function sessionDetail({ session: s, release, recent, tools }, ctx, own) {
  const ring = release ? ui.Ring({ createdAt: release.createdAt, expiresAt: release.expiresAt }) : null;
  if (ring) own.rings.push(ring);
  const rows = factRows(s, tools, release && ring ? [`${release.id} ${release.title} `, ring.el] : t('common.none'));
  const list = ui.Feed({ variant: 'mini' });
  for (const e of recent) list.append(entryRow(e, { onOpen: ctx.openEntry }));
  return ui.Stack({ gap: 'sm', children: [
    ui.Stack({ dir: 'row', gap: 'md', children: [ui.Text({ text: `s-${shortSession(s.id)}`, mono: true, as: 'h3' }), s.live ? ui.Stack({ dir: 'row', gap: 'xs', children: [ui.LiveDot(), ui.Text({ text: t('sessions.live'), tone: 'ok' })] }) : ui.Text({ text: t('sessions.ended'), tone: 'note' })] }),
    ui.Facts({ rows }),
    ui.Stack({ dir: 'row', gap: 'sm', children: [
      ui.Button({ label: t('sessions.release_button', { hours: RELEASE_HOURS }), variant: 'primary', write: true, disabled: !s.live, onClick: () => ctx.go('approvals', { release: 'session', session: s.id }) }),
      s.tainted ? ui.Cli({ text: `zaslon taint clear ${s.id}` }) : null,
    ] }),
    ui.Heading({ text: t('sessions.recent') }),
    list.el,
  ] });
}
