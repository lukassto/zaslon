import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { messageOf, note } from './kit.js';

const DAYS = 14;

/**
 * Replay of the last 14 days under the draft: how many past calls would get another verdict.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {ReturnType<typeof import('./rules-state.js').createDraft>} draft
 */
export function replayPane(ctx, draft) {
  const out = ui.Stack({ gap: 'sm', children: [] });
  let last = /** @type {any} */ (null);
  async function run() {
    if (!draft.valid()) return out.replaceChildren(note(t('rules.replay.errors')));
    out.replaceChildren(ui.Skeleton({ rows: 3 }));
    try {
      last = await ctx.admin.replayDiff({ text: draft.text(), since_days: DAYS });
      const lowered = last.examples.filter((/** @type {any} */ x) => x.from === 'deny' && x.to !== 'deny').length;
      out.replaceChildren(
        ui.Text({ as: 'p', text: t('rules.replay.summary', { changed: last.changed, calls: last.calls, shapes: last.examples.length, lowered }) }),
        last.examples.length ? ui.Table({ columns: [t('rules.replay.col.command'), t('rules.replay.col.before'), t('rules.replay.col.after'), t('rules.replay.col.rule')], rows: last.examples.map((/** @type {any} */ x) => ({ loosened: ['allow', 'ask', 'deny'].indexOf(x.to) < ['allow', 'ask', 'deny'].indexOf(x.from), cells: [ui.Text({ text: x.shape, mono: true }), ui.Chip({ verdict: x.from }), ui.Chip({ verdict: x.to }), ui.Text({ text: x.rule, mono: true })] })) }) : note(t('rules.replay.none')),
      );
    } catch (e) {
      out.replaceChildren(ui.Notice({ tone: 'bad', body: messageOf(e) }));
    }
  }
  const el = ui.Stack({ gap: 'sm', children: [ui.Heading({ text: t('rules.replay.title'), variant: 'section', hint: t('rules.replay.dry_run'), action: ui.Button({ label: t('rules.replay.button', { days: DAYS }), size: 'sm', onClick: run }) }), out] });
  return { el, run, last: () => last };
}
