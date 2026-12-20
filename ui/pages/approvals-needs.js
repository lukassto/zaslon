/** The Needs you tab of Asks: what waits for the person. Today that is a tainted session that is still running. */
import { ui } from '../index.js';
import { LIVE_WINDOW_MS } from '../api/contract.js';
import { clock } from '../lib/clock.js';
import { formatAgo } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { releaseSession } from './release-session.js';
import { reasonOf } from './taint-text.js';

/** @param {{ last: string }} s @returns {boolean} The session made a call recently enough to count as running. */
export const isLive = (s) => clock().now() - Date.parse(s.last) < LIVE_WINDOW_MS;

/**
 * @param {{ items: any[] }} list The answer of `taintedSessions`.
 * @returns {any[]} The sessions that are tainted and still running, newest call first.
 */
export const waiting = (list) => list.items.filter(isLive).sort((a, b) => Date.parse(b.last) - Date.parse(a.last));

/**
 * The sessions that wait, as hairline rows. Looking is the quiet action and releasing is the one that writes; the
 * page's own primary ("Review next") sits in the header.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {any[]} items
 * @param {() => Promise<void>} refresh
 * @returns {HTMLElement}
 */
export function needsTab(ctx, items, refresh) {
  const row = (/** @type {any} */ s) => ui.Needrow({
    kicker: t('approvals.needs.kicker'),
    meta: formatAgo(Date.parse(s.last), clock().now()),
    title: reasonOf(s.sources),
    sub: t('approvals.needs.meta', { id: s.id, project: s.project || t('sessions.unknown'), calls: s.calls }),
    actions: [
      ui.Button({ label: t('approvals.needs.open'), variant: 'ghost', size: 'sm', onClick: () => ctx.go('sessions', { session: s.id }) }),
      ui.Button({ label: t('approvals.needs.release'), size: 'sm', write: true, onClick: () => void releaseSession(ctx, s.id, refresh) }),
    ],
  });
  return items.length ? ui.Stack({ gap: 'none', children: items.map(row) }) : ui.Empty({ text: t('approvals.needs.empty') });
}
