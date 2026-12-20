import { ui } from '../index.js';
import { lineDiff } from '../lib/linediff.js';
import { t } from '../lib/i18n.js';
import { note } from './kit.js';

/**
 * The changes of the draft against the saved file, as a diff. It follows the draft as it is typed, so the person sees
 * exactly which lines a save would write before the replay says what that does to past calls.
 * @param {ReturnType<typeof import('./rules-state.js').createDraft>} draft
 * @param {string} saved The text of the saved policy file.
 * @returns {{ el: HTMLElement }}
 */
export function diffPane(draft, saved) {
  const body = ui.Stack({ children: [] });
  const paint = () => {
    const lines = lineDiff(saved, draft.text());
    body.replaceChildren(lines.length ? ui.Codeblock({ variant: 'diff', diff: lines }) : note(t('rules.diff.none')));
  };
  draft.onChange(paint);
  paint();
  return { el: ui.Stack({ gap: 'sm', children: [ui.Heading({ text: t('rules.diff.title'), variant: 'section', hint: t('rules.diff.hint') }), body] }) };
}
