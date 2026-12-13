import { ui } from '../index.js';
import { messageOf, note } from './kit.js';

/**
 * Try a command under the current policy and under the draft; a dry run that writes no audit entry.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {ReturnType<typeof import('./rules-state.js').createDraft>} draft
 * @returns {{ el: HTMLElement, focus: () => void }}
 */
export function tryBox(ctx, draft) {
  const hint = 'Type a command to see the verdict, the deciding rule and every layer that matched.';
  const out = ui.Stack({ gap: 'sm', children: [note(hint)] });
  let taint = false;
  let useDraft = false;
  const input = ui.Input({ kind: 'command', label: 'Try a command', placeholder: 'Try a command, e.g. git push --force origin main' });
  async function run() {
    const command = input.value.trim();
    if (!command) return out.replaceChildren(note(hint));
    try {
      const r = await ctx.admin.tryRule({ text: useDraft ? draft.text() : '', command, taint: taint ? 'untrusted' : 'none' });
      out.replaceChildren(ui.Card({ title: 'Verdict', body: ui.Stack({ gap: 'sm', children: [
        ui.Layerlist([{ id: r.rule, chip: ui.Chip({ verdict: r.verdict }), layer: useDraft ? 'with the draft' : 'current policy', wins: true }, { id: r.current_rule, chip: ui.Chip({ verdict: r.current_verdict }), layer: 'current policy' }]),
        ui.Codeblock({ text: command }),
        r.reason ? note(r.reason) : null,
        r.changed ? ui.Notice({ tone: 'warn', body: `The draft changes this verdict from ${r.current_verdict} to ${r.verdict}.` }) : null,
        ui.Cli({ text: `zaslon try ${JSON.stringify(command)}`, onCopy: ctx.copy }),
      ] }) }));
    } catch (e) {
      out.replaceChildren(ui.Notice({ tone: 'bad', body: messageOf(e) }));
    }
  }
  input.addEventListener('input', run);
  draft.onChange((source) => { if (source !== 'try') run(); });
  const el = ui.Stack({ gap: 'sm', children: [
    ui.Stack({ dir: 'row', gap: 'sm', align: 'start', children: [ui.Text({ text: 'try', mono: true, tone: 'accent' }), input] }),
    ui.Stack({ dir: 'row', gap: 'md', justify: 'between', children: [
      ui.Stack({ dir: 'row', gap: 'md', children: [ui.Check({ label: 'Session is tainted', onChange: (v) => { taint = v; run(); } }), ui.Check({ label: 'Include draft rules', checked: false, onChange: (v) => { useDraft = v; run(); } })] }),
      ui.Pill({ variant: 'dry', text: 'dry run, no audit entry' }),
    ] }),
    out,
  ] });
  return { el, focus: () => input.focus() };
}
