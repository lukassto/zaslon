import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { formatAbs, formatAgo } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { note } from './kit.js';

/** @param {readonly any[]} held @returns {Node} Patterns seen but not suggested yet, each with the reason. */
export function heldPane(held) {
  if (!held.length) return ui.Empty({ text: t('learn.held.empty') });
  return ui.Stack({ children: [
    note(t('learn.held.note')),
    ui.Table({ columns: [t('learn.held.col.pattern'), t('learn.col.project'), t('learn.held.col.why')], rows: held.map((x) => ({ cells: [ui.Text({ text: x.shape, mono: true }), x.project, x.reason] })) }),
  ] });
}

/**
 * What came of earlier suggestions: the learned approvals that were made and the shapes that were dismissed.
 * @param {{ approvals: readonly any[], dismissed: readonly any[] }} state
 * @returns {Node}
 */
export function historyPane({ approvals, dismissed }) {
  const now = clock().now();
  const rows = [
    ...approvals.map((a) => ({ at: Date.parse(a.created), cells: [ui.Text({ text: a.shape, mono: true }), a.scope.value, t(a.in_force ? 'learn.history.active' : 'learn.history.ended'), formatAbs(Date.parse(a.expires))] })),
    ...dismissed.map((d) => ({ at: Date.parse(d.at), cells: [ui.Text({ text: d.shape, mono: true }), d.project, t('learn.history.dismissed'), formatAgo(Date.parse(d.at), now)] })),
  ].sort((a, b) => b.at - a.at);
  if (!rows.length) return ui.Empty({ text: t('learn.history.empty') });
  return ui.Table({ columns: [t('learn.col.shape'), t('learn.col.project'), t('learn.history.col.state'), t('learn.history.col.when')], rows });
}
