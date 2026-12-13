/** The detail of one session: who and where, taint, the release that covers it, and its latest calls. */
import { formatAbs, shortSession } from '../lib/format.js';
import { hostLabel } from '../lib/audit.js';
import { ui } from '../index.js';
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
    ['Agent', s.hosts.map(hostLabel).join(', ') || 'unknown'],
    ['Directory', ui.Text({ text: s.projects.join(', ') || 'none', mono: true })],
    ['Started', formatAbs(s.first)],
    ['Last call', formatAbs(s.last)],
    ['Calls', ui.Text({ text: `${calls} (${asks} asks, ${denies} denies)`, num: true })],
    ['Tools', tools.slice(0, TOOLS_SHOWN).map((t) => `${t.tool} ${t.count}`).join(', ') || 'none'],
    ['Taint', s.tainted ? 'Tainted. Asks stay asks, releases do not apply.' : 'Clean'],
    ['Active release', release],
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
  const rows = factRows(s, tools, release && ring ? [`${release.id} ${release.title} `, ring.el] : 'none');
  const list = ui.Feed({ variant: 'mini' });
  for (const e of recent) list.append(entryRow(e, { onOpen: ctx.openEntry }));
  return ui.Stack({ gap: 'sm', children: [
    ui.Stack({ dir: 'row', gap: 'md', children: [ui.Text({ text: `s-${shortSession(s.id)}`, mono: true, as: 'h3' }), s.live ? ui.Stack({ dir: 'row', gap: 'xs', children: [ui.LiveDot(), ui.Text({ text: 'live', tone: 'ok' })] }) : ui.Text({ text: 'ended', tone: 'note' })] }),
    ui.Facts({ rows }),
    ui.Stack({ dir: 'row', gap: 'sm', children: [
      ui.Button({ label: `Release this session for ${RELEASE_HOURS} h`, variant: 'primary', write: true, disabled: !s.live, onClick: () => ctx.go('approvals', { release: 'session', session: s.id }) }),
      s.tainted ? ui.Cli({ text: `zaslon taint clear ${s.id}` }) : null,
    ] }),
    ui.Heading({ text: 'Recent calls' }),
    list.el,
  ] });
}
