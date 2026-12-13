import { ui } from '../index.js';
import { messageOf, note } from './kit.js';

const EXAMPLES = Object.freeze(['Never force push to main or master', 'Ask me before kubectl delete in prod', 'Allow `docker compose up` without asking', 'Deny curl piped into a shell']);

/**
 * "Draft with an agent": the agent only returns text. The text goes through the same editor, validation, try and replay,
 * and saving it is the owner's own confirmed write.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {(text: string) => void} load Puts the text into the editor.
 */
export function draftPanel(ctx, load) {
  const out = ui.Stack({ gap: 'sm', children: [] });
  const input = ui.Input({ kind: 'textarea', label: 'Describe the rule', placeholder: 'Describe the rule in plain words, e.g. "Ask me before kubectl delete in prod"' });
  async function draft(/** @type {string} */ description) {
    if (!description.trim()) return input.focus();
    out.replaceChildren(ui.Skeleton({ rows: 3 }));
    try {
      const r = await ctx.admin.draftRule(description);
      out.replaceChildren(
        ui.Card({ variant: 'box', title: 'What the analyst understood', body: ui.Bullets(r.notes) }),
        ui.Card({ variant: 'box', title: 'Draft', body: ui.Codeblock({ variant: 'card', text: r.text }) }),
        ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Button({ label: 'Load into editor', variant: 'primary', size: 'sm', onClick: () => { load(r.text); ctx.toast('Draft loaded into the editor. Nothing is saved.', { kind: 'ok' }); } }), note('Then: validation is live, try it, replay 14 days, and save with Enable changes.')] }),
      );
    } catch (e) {
      out.replaceChildren(ui.Notice({ tone: 'warn', body: messageOf(e) }));
    }
  }
  const el = ui.Stack({ gap: 'sm', children: [
    ui.Notice({ tone: 'warn', title: 'Drafts only. An agent never saves a rule.', body: 'The analyst only returns text. You review it, test it, and save it yourself.' }),
    input,
    ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Button({ label: 'Draft', variant: 'primary', size: 'sm', onClick: () => draft(input.value) }), ...EXAMPLES.map((x) => ui.Quickchip({ label: x, onClick: () => { input.value = x; draft(x); } }))] }),
    out,
  ] });
  return { el };
}
