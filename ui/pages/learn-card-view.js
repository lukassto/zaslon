import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { formatAgo } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { caseOf } from './learn-case.js';
import { Loaded, lifetime } from './kit.js';

/**
 * The card of one suggestion: the facts, the case that loads under them, and the decisions. Approve is the only primary.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {any} s
 * @param {{ at: number, total: number, step: (by: number) => void, later: (s: any) => void, approve: (s: any) => Promise<void>, dismiss: (s: any) => void }} o
 * @returns {HTMLElement}
 */
export function suggestionCard(ctx, s, { at, total, step, later, approve, dismiss }) {
  const facts = ui.Facts({ rows: [[t('learn.fact.asked'), t('learn.times_on_days', { runs: s.runs, days: s.distinct_days })], [t('learn.fact.rule'), s.rule], [t('learn.fact.project'), s.project], [t('learn.fact.last_seen'), formatAgo(Date.parse(s.last_seen), clock().now())]] });
  const evidence = Loaded(() => ctx.admin.learnEvidence(s.id), caseOf);
  const pager = total > 1 ? ui.Stack({ dir: 'row', gap: 'sm', children: [
    ui.Text({ text: t('learn.pager', { n: at + 1, total }), tone: 'dim', num: true }),
    ui.Button({ label: t('learn.previous'), variant: 'ghost', size: 'sm', onClick: () => step(-1) }),
    ui.Button({ label: t('learn.next'), variant: 'ghost', size: 'sm', onClick: () => step(1) }),
  ] }) : undefined;
  const foot = ui.Stack({ dir: 'row', gap: 'sm', justify: 'between', children: [
    ui.Text({ text: t('learn.approve_hint', { days: lifetime(s.suggested_lifetime_seconds) }), tone: 'dim' }),
    ui.Stack({ dir: 'row', gap: 'sm', children: [
      ui.Button({ label: t('common.dismiss'), variant: 'ghost', kbd: 'd', onClick: () => dismiss(s) }),
      total > 1 ? ui.Button({ label: t('common.later'), variant: 'ghost', onClick: () => later(s) }) : null,
      ui.Button({ label: t('common.approve'), variant: 'primary', write: true, kbd: 'a', onClick: () => void approve(s) }),
    ] }),
  ] });
  return ui.Card({ title: t('learn.title', { shape: s.shape, runs: s.runs }), actions: pager, body: ui.Stack({ gap: 'lg', children: [ui.Text({ text: t('learn.not_urgent'), tone: 'dim', as: 'p' }), facts, evidence.el, foot] }) });
}
