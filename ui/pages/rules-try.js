import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { SAMPLES } from '../lib/try-samples.js';
import { messageOf, note } from './kit.js';

/**
 * Try a command under the current policy and under the draft; a dry run that writes no audit entry.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {ReturnType<typeof import('./rules-state.js').createDraft>} draft
 * @returns {{ el: HTMLElement, focus: () => void, preset: (command: string) => void }}
 */
export function tryBox(ctx, draft) {
  const hint = t('rules.try.empty');
  const out = ui.Stack({ gap: 'sm', children: [note(hint)] });
  let taint = false;
  let useDraft = false;
  const input = ui.Input({ kind: 'command', label: t('rules.try.label'), placeholder: t('rules.try.placeholder') });
  const withDraft = ui.Check({ label: t('rules.try.include_draft'), checked: false, onChange: (v) => { useDraft = v; run(); } });
  async function run() {
    const command = input.value.trim();
    if (!command) return out.replaceChildren(note(hint));
    try {
      const r = await ctx.admin.tryRule({ text: useDraft ? draft.text() : '', command, taint: taint ? 'untrusted' : 'none' });
      out.replaceChildren(ui.Card({ title: t('common.verdict'), body: ui.Stack({ gap: 'sm', children: [
        ui.Layerlist([{ id: r.rule, chip: ui.Chip({ verdict: r.verdict }), layer: useDraft ? t('rules.try.layer_draft') : t('rules.try.layer_current'), wins: true }, { id: r.current_rule, chip: ui.Chip({ verdict: r.current_verdict }), layer: t('rules.try.layer_current') }]),
        ui.Codeblock({ text: command }),
        r.reason ? note(r.reason) : null,
        r.changed ? ui.Notice({ tone: 'warn', body: t('rules.try.changed', { from: r.current_verdict, to: r.verdict }) }) : null,
        ui.Cli({ text: `zaslon try ${JSON.stringify(command)}`, onCopy: ctx.copy }),
      ] }) }));
    } catch (e) {
      out.replaceChildren(ui.Notice({ tone: 'bad', body: messageOf(e) }));
    }
  }
  input.addEventListener('input', run);
  draft.onChange((source) => { if (source !== 'try') run(); });
  const samples = ui.Stack({ dir: 'row', gap: 'sm', children: SAMPLES.map((c) => ui.Quickchip({ label: c, onClick: () => { input.value = c; void run(); } })) });
  const el = ui.Stack({ gap: 'sm', children: [
    ui.Stack({ dir: 'row', gap: 'sm', align: 'start', children: [ui.Text({ text: t('rules.try.prefix'), mono: true, tone: 'accent' }), input] }),
    ui.Stack({ dir: 'row', gap: 'md', justify: 'between', children: [
      ui.Stack({ dir: 'row', gap: 'md', children: [ui.Check({ label: t('rules.try.tainted'), onChange: (v) => { taint = v; run(); } }), withDraft] }),
      ui.Pill({ variant: 'dry', text: t('rules.try.pill') }),
    ] }),
    out,
    samples,
  ] });
  /** Types a command and judges it under the draft, as a rule made from a call asks for. */
  function preset(/** @type {string} */ command) {
    input.value = command;
    useDraft = true;
    const box = withDraft.querySelector('input');
    if (box) box.checked = true;
    void run();
  }
  return { el, focus: () => input.focus(), preset };
}
