/** One audit row as the lists show it. Overview, Activity, Sessions and Search build their rows here. */
import { clock } from '../lib/clock.js';
import { formatClock, formatHm, shortSession } from '../lib/format.js';
import { ui } from '../index.js';
import { BY_LABELS } from '../components/explain/index.js';

/**
 * @param {import('../api/types.js').Entry} e
 * @param {{ onOpen: (e: import('../api/types.js').Entry) => void, day?: boolean }} options `day` shows hh:mm for lists that carry day headings.
 * @returns {HTMLButtonElement}
 */
export function entryRow(e, { onOpen, day = false }) {
  return ui.Feedrow({
    time: day ? formatHm(e.ts) : formatClock(e.ts),
    chip: { verdict: e.verdict, ...(e.outcome ? { outcome: e.outcome } : {}), monitored: e.monitored },
    rule: e.rule,
    cmd: e.cmd,
    by: BY_LABELS[e.by] + (e.outcome ? ` (${e.outcome})` : ''),
    session: shortSession(e.session) + (e.sub !== 'main' ? ` · ${e.sub}` : ''),
    tainted: e.tainted,
    onClick: () => onOpen(e),
  });
}

/** @returns {number} Now, for pages that label rows relative to the clock. */
export const now = () => clock().now();
