import { ui } from '../index.js';
import { FILE_HEAD, upsertRule } from '../lib/policyfile.js';
import { Loaded, note } from './kit.js';
import { draftPanel } from './rules-draft.js';
import { editorCard } from './rules-editor.js';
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
    const browser = rulesBrowser(ctx, { select: ctx.params.rule, onStart: (r) => load(upsertRule(draft.text(), { id: `user.${r.id.split('.')[1] ?? 'rule'}-local`, verdict: r.verdict, commands: '', words: '', reason: `Override of ${r.id} for this machine.`, alternative: '', match: [], notMatch: [] })) });
    if (ctx.params.try) queueMicrotask(tryIt.focus);
    return ui.Stack({ gap: 'lg', children: [
      ui.Card({ title: 'Try a command', body: tryIt.el }),
      ui.Card({ title: 'Rule browser', body: browser.el }),
      ui.Card({ title: 'Draft with an agent', body: draftPanel(ctx, load).el }),
      ui.Stack({ dir: 'split', children: [editor.el, replay.el] }),
    ] });
  });
  return { el: ui.Stack({ gap: 'lg', children: [note('Browse rules, try a command, draft with an agent, edit the policy and replay 14 days. Saving needs Enable changes.'), body.el] }) };
}
