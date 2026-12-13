/** The detail of one session: who and where, taint, the release that covers it, and its latest calls. */
import { formatAbs } from '../lib/format.js';
import { ui } from '../index.js';
import { entryRow } from '../app/entryrow.js';

const RELEASE_HOURS = 1;

/**
 * @param {import('../api/types.js').SessionDetail} detail
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ rings: { destroy: () => void }[] }} own Rings that the page must stop when it goes.
 * @returns {HTMLElement}
 */
export function sessionDetail({ session: s, release, recent, fingerprints }, ctx, own) {
  const ring = release ? ui.Ring({ createdAt: release.createdAt, expiresAt: release.expiresAt }) : null;
  if (ring) own.rings.push(ring);
  const { calls, asks, denies } = s.stats;
  /** @type {[string, import('../lib/dom.js').Child][]} */
  const rows = [
    ['Agent', `${s.agent} (${s.host})`],
    ['Directory', ui.Text({ text: s.cwd, mono: true })],
    ['Started', formatAbs(s.started)],
    ['Calls', ui.Text({ text: `${calls} (${asks} asks, ${denies} denies)`, num: true })],
    ['Taint', s.taint ? `Tainted: ${s.taint}. Asks stay asks, releases do not apply.` : 'Clean'],
    ['Secret fingerprints', ui.Text({ text: `${fingerprints} tracked (values are never stored)`, num: true })],
    ['Active release', release && ring ? [`${release.id} ${release.title} `, ring.el] : 'none'],
  ];
  const list = ui.Feed({ variant: 'mini' });
  for (const e of recent) list.append(entryRow(e, { onOpen: ctx.openEntry }));
  return ui.Stack({ gap: 'sm', children: [
    ui.Stack({ dir: 'row', gap: 'md', children: [ui.Text({ text: s.id, mono: true, as: 'p' }), s.live ? ui.Stack({ dir: 'row', gap: 'xs', children: [ui.LiveDot(), ui.Text({ text: 'live', tone: 'ok' })] }) : ui.Text({ text: 'ended', tone: 'note' })] }),
    ui.Facts({ rows }),
    ui.Stack({ dir: 'row', gap: 'sm', children: [
      ui.Button({ label: `Release this session for ${RELEASE_HOURS} h`, variant: 'primary', write: true, disabled: !s.live, onClick: () => ctx.go('approvals', { release: 'session', session: s.id }) }),
      s.taint ? ui.Cli({ text: `zaslon taint clear ${s.id}` }) : null,
    ] }),
    ui.Heading({ text: 'Recent calls' }),
    list.el,
  ] });
}
