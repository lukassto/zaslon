/** One audit row as the lists show it. Overview, Activity, Sessions and Search build their rows here. */
import { clock } from '../lib/clock.js';
import { formatClock, formatDateHm, formatHm, shortSession } from '../lib/format.js';
import { ui } from '../index.js';
import { BY_LABELS, decidedBy } from '../lib/audit.js';

/**
 * @param {import('../api/types.js').Entry} e
 * @param {{ onOpen: (e: import('../api/types.js').Entry) => void, day?: boolean, dated?: boolean, repeat?: { count: number, since: string } }} options `day` shows hh:mm for lists that carry day headings; `dated` shows the date with hh:mm for lists without them; `repeat` marks a row that stands for several identical decisions.
 * @returns {HTMLButtonElement}
 */
export function entryRow(e, { onOpen, day = false, dated = false, repeat }) {
  return ui.Feedrow({
    id: e.id,
    time: dated ? formatDateHm(e.ts, now()) : day ? formatHm(e.ts) : formatClock(e.ts),
    chip: { verdict: e.verdict, monitored: e.monitored },
    rule: e.rule,
    cmd: e.cmd,
    by: BY_LABELS[decidedBy(e)],
    session: shortSession(e.session),
    tainted: e.tainted,
    repeat,
    onClick: () => onOpen(e),
  });
}

/** @returns {number} Now, for pages that label rows relative to the clock. */
export const now = () => clock().now();
