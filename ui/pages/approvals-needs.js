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
 * @param {import('../app/context.js').AppContext} ctx
 * @param {any[]} items
 * @param {() => Promise<void>} refresh
 * @returns {HTMLElement}
 */
export function needsTab(ctx, items, refresh) {
  const card = (/** @type {any} */ s) => ui.Card({
    title: t('approvals.needs.session', { id: s.id }),
    body: ui.Stack({ gap: 'sm', children: [
      ui.Text({ text: t('approvals.needs.kicker'), tone: 'note' }),
      ui.Text({ text: reasonOf(s.sources), as: 'p' }),
      ui.Text({ text: t('approvals.needs.meta', { project: s.project || t('sessions.unknown'), calls: s.calls, ago: formatAgo(Date.parse(s.last), clock().now()) }), tone: 'note', as: 'p' }),
      ui.Stack({ dir: 'row', gap: 'sm', children: [
        ui.Button({ label: t('approvals.needs.release'), variant: 'primary', write: true, onClick: () => void releaseSession(ctx, s.id, refresh) }),
        ui.Button({ label: t('approvals.needs.open'), onClick: () => ctx.go('sessions', { session: s.id }) }),
      ] }),
    ] }),
  });
  return ui.Stack({ gap: 'sm', children: [
    ui.Heading({ text: t('approvals.needs.title'), variant: 'section', hint: t('approvals.needs.hint') }),
    items.length ? ui.Stack({ gap: 'sm', children: items.map(card) }) : ui.Empty({ text: t('approvals.needs.empty') }),
  ] });
}
