import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { FILE_HEAD, upsertRule } from '../lib/policyfile.js';
import { Loaded } from './kit.js';
import { draftPanel } from './rules-draft.js';
import { editorCard } from './rules-editor.js';
import { fromEventCard } from './rules-from-event.js';
import { rulesBrowser } from './rules-browser.js';
import { replayCard } from './rules-replay.js';
import { createDraft } from './rules-state.js';
import { tryBox } from './rules-try.js';

/** Store key that hands a draft from another page (Query) to this one. */
export const DRAFT_KEY = 'rules.draft';

/**
 * Rules and policy: try a command, browse rules, draft with an agent, edit the policy and replay 14 days.
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx) {
  const body = Loaded(() => ctx.admin.policy(), (file) => {
    const handed = ctx.params.draft ? ctx.storage.get(DRAFT_KEY) : null;
    const draft = createDraft(handed || file.text || FILE_HEAD);
    const tryIt = tryBox(ctx, draft);
    const replay = replayCard(ctx, draft);
    const editor = editorCard(ctx, draft, file);
    const load = (/** @type {string} */ text) => {
      draft.set(text);
      editor.el.scrollIntoView?.({ block: 'start' });
    };
    const browser = rulesBrowser(ctx, { select: ctx.params.rule, onStart: (r) => load(upsertRule(draft.text(), { id: `user.${r.id.split('.')[1] ?? 'rule'}-local`, verdict: r.verdict, commands: '', words: '', reason: t('rules.override_reason', { id: r.id }), alternative: '', match: [], notMatch: [] })) });
    if (ctx.params.try) queueMicrotask(tryIt.focus);
    // A rule made from a recorded call: the draft is in the editor, the try box holds the command and the replay has run.
    const fromCall = ctx.params.from ? fromEventCard(ctx, draft, { event: ctx.params.from, onDrafted: async (r) => {
      if (r.block && r.tool === 'Bash') tryIt.preset(r.match);
      if (!r.block) return;
      await editor.validate();
      await replay.run();
    } }) : null;
    void fromCall?.load();
    const tryCard = ui.Card({ title: t('rules.card.try'), body: tryIt.el });
    const browserCard = ui.Card({ title: t('rules.card.browser'), body: browser.el });
    const draftCard = ui.Card({ title: t('rules.card.draft'), body: draftPanel(ctx, load).el });
    const work = ui.Stack({ dir: 'split', children: [editor.el, replay.el] });
    // Arriving from a call, the draft and its replay come right under the card that made them.
    return ui.Stack({ gap: 'lg', children: fromCall ? [fromCall.el, work, tryCard, browserCard, draftCard] : [tryCard, browserCard, draftCard, work] });
  });
  return { el: body.el };
}
