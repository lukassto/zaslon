import { ui } from '../index.js';
import { messageOf, note } from './kit.js';

const DAYS = 14;

/**
 * Replay of the last 14 days under the draft: how many past calls would get another verdict.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {ReturnType<typeof import('./rules-state.js').createDraft>} draft
 */
export function replayCard(ctx, draft) {
  const out = ui.Stack({ gap: 'sm', children: [] });
  let last = /** @type {any} */ (null);
  async function run() {
    if (!draft.valid()) return out.replaceChildren(note('The draft has errors. Fix them to replay.'));
    out.replaceChildren(ui.Skeleton({ rows: 3 }));
    try {
      last = await ctx.admin.replayDiff({ text: draft.text(), since_days: DAYS });
      const lowered = last.examples.filter((/** @type {any} */ x) => x.from === 'deny' && x.to !== 'deny').length;
      out.replaceChildren(
        ui.Text({ as: 'p', text: `${last.changed} of ${last.calls} past calls would change across ${last.examples.length} shapes. ${lowered ? `${lowered} deny verdicts would be lowered. This cannot be saved.` : 'No deny verdict changes.'}` }),
        last.examples.length ? ui.Table({ columns: ['Command', 'Before', 'After', 'Rule'], rows: last.examples.map((/** @type {any} */ x) => ({ loosened: ['allow', 'ask', 'deny'].indexOf(x.to) < ['allow', 'ask', 'deny'].indexOf(x.from), cells: [ui.Text({ text: x.shape, mono: true }), ui.Chip({ verdict: x.from }), ui.Chip({ verdict: x.to }), ui.Text({ text: x.rule, mono: true })] })) }) : note('No past call changes verdict. The rule is new ground.'),
      );
    } catch (e) {
      out.replaceChildren(ui.Notice({ tone: 'bad', body: messageOf(e) }));
    }
  }
  const el = ui.Card({ title: 'Replay diff', actions: ui.Button({ label: `Replay last ${DAYS} days`, size: 'sm', onClick: run }), body: ui.Stack({ gap: 'sm', children: [note('Draft against current policy, as a dry run.'), out] }) });
  return { el, run, last: () => last };
}
