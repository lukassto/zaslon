import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { messageOf, note } from './kit.js';

/** Keys, not words: the language can change while the page is open. */
const EXAMPLES = Object.freeze(['force_push', 'kubectl_delete', 'docker_compose', 'curl_shell']);

/**
 * "Draft with an agent": the agent only returns text. The text goes through the same editor, validation, try and replay,
 * and saving it is the owner's own confirmed write.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {(text: string) => void} load Puts the text into the editor.
 */
export function draftPanel(ctx, load) {
  const out = ui.Stack({ gap: 'sm', children: [] });
  const input = ui.Input({ kind: 'textarea', label: t('rules.draft.describe'), placeholder: t('rules.draft.placeholder') });
  async function draft(/** @type {string} */ description) {
    if (!description.trim()) return input.focus();
    out.replaceChildren(ui.Skeleton({ rows: 3 }));
    try {
      const r = await ctx.admin.draftRule(description);
      out.replaceChildren(
        ui.Card({ variant: 'box', title: t('rules.draft.understood'), body: ui.Bullets(r.notes) }),
        ui.Card({ variant: 'box', title: t('rules.draft.result'), body: ui.Codeblock({ variant: 'card', text: r.text }) }),
        ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Button({ label: t('rules.draft.load'), variant: 'primary', size: 'sm', onClick: () => { load(r.text); ctx.toast(t('rules.draft.loaded'), { kind: 'ok' }); } }), note(t('rules.draft.then'))] }),
      );
    } catch (e) {
      out.replaceChildren(ui.Notice({ tone: 'warn', body: messageOf(e) }));
    }
  }
  const el = ui.Stack({ gap: 'sm', children: [
    ui.Notice({ tone: 'warn', title: t('rules.draft.only_title'), body: t('rules.draft.only_body') }),
    input,
    ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Button({ label: t('rules.draft.button'), variant: 'primary', size: 'sm', onClick: () => draft(input.value) }), ...EXAMPLES.map((id) => t(`rules.draft.example.${id}`)).map((x) => ui.Quickchip({ label: x, onClick: () => { input.value = x; draft(x); } }))] }),
    out,
  ] });
  return { el };
}
