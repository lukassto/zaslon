import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { readRule, splitRules, upsertRule } from '../lib/policyfile.js';
import { saveDraft } from './rules-save.js';
import { t } from '../lib/i18n.js';
import { messageOf, note } from './kit.js';

const VALIDATE_MS = 250;
/** Value of the "new rule" choice; the words for it come from the catalogue. */
const NEW_RULE = ':new';
const BLANK = Object.freeze({ id: 'user.my-rule', verdict: 'ask', commands: '', words: '', reason: '', alternative: '', match: [], notMatch: [] });

/** The form fields of one rule, as inputs bound to one callback. */
function ruleForm(/** @type {(f: import('../lib/policyfile.js').RuleFields) => void} */ onChange) {
  const lines = (/** @type {string} */ v) => v.split('\n').map((x) => x.trim()).filter(Boolean);
  const mk = (/** @type {string} */ label, /** @type {object} */ extra = {}) => ui.Input({ label, onInput: () => onChange(read()), ...extra });
  const f = {
    id: mk(t('rules.editor.input.id')), verdict: mk(t('common.verdict'), { kind: 'select', options: ['allow', 'ask', 'deny'] }), commands: mk(t('rules.editor.input.commands')), words: mk(t('rules.editor.input.words')),
    reason: mk(t('rules.editor.input.reason')), alternative: mk(t('rules.editor.input.alternative')), match: mk(t('rules.editor.input.match'), { kind: 'textarea' }), notMatch: mk(t('rules.editor.input.not_match'), { kind: 'textarea' }),
  };
  /** The lines that the form has no field for, kept so that editing the form never drops a scope or a match limit. */
  let rest = /** @type {import('../lib/policyfile.js').RuleFields['rest']} */ (undefined);
  const read = () => ({ id: f.id.value, verdict: f.verdict.value, commands: f.commands.value, words: f.words.value, reason: f.reason.value, alternative: f.alternative.value, match: lines(f.match.value), notMatch: lines(f.notMatch.value), ...(rest ? { rest } : {}) });
  const fields = [[t('rules.editor.field.id'), f.id], [t('common.verdict'), f.verdict], [t('rules.editor.field.commands'), f.commands], [t('rules.editor.field.words'), f.words], [t('rules.editor.field.reason'), f.reason], [t('rules.editor.field.alternative'), f.alternative], [t('rules.editor.field.match'), f.match], [t('rules.editor.field.not_match'), f.notMatch]];
  return {
    el: ui.Stack({ dir: 'split', children: fields.map(([label, control]) => ui.Field({ label: /** @type {string} */ (label), control: /** @type {Node} */ (control) })) }),
    fill(/** @type {import('../lib/policyfile.js').RuleFields} */ r) {
      rest = r.rest;
      f.id.value = r.id; f.verdict.value = r.verdict; f.commands.value = r.commands; f.words.value = r.words; f.reason.value = r.reason; f.alternative.value = r.alternative;
      f.match.value = r.match.join('\n'); f.notMatch.value = r.notMatch.join('\n');
    },
  };
}

/**
 * The policy editor: the file as YAML or one rule as a form, validated by the server as you type, saved with confirmation.
 * The Save button belongs to the page header, which calls `save`.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {ReturnType<typeof import('./rules-state.js').createDraft>} draft
 * @param {{ text: string, hash: string }} file The saved policy file.
 */
export function policyEditor(ctx, draft, file) {
  let baseHash = file.hash;
  let seq = 0;
  /** @type {unknown} */
  let timer;
  const status = ui.Stack({ gap: 'sm', children: [] });
  const yaml = ui.Editor({ kind: 'yaml', label: t('rules.editor.yaml'), value: draft.text(), rows: 14, onInput: (t) => draft.set(t, 'editor') });
  const pickHost = ui.Stack({ children: [] });
  const form = ruleForm((r) => {
    const next = upsertRule(draft.text(), r);
    draft.set(next, 'form');
    yaml.set(next);
  });
  const formPane = ui.Stack({ gap: 'sm', children: [ui.Field({ label: t('rules.editor.rule_in_file'), control: pickHost }), form.el] });
  formPane.hidden = true;
  const show = (/** @type {string} */ id) => form.fill(id === NEW_RULE ? BLANK : readRule(splitRules(draft.text()).blocks.find((b) => b.id === id)?.text ?? ''));
  const syncForm = (/** @type {string} */ id = '') => {
    const ids = splitRules(draft.text()).blocks.map((b) => b.id);
    const value = ids.includes(id) ? id : (ids[0] ?? NEW_RULE);
    pickHost.replaceChildren(ui.Input({ kind: 'select', label: t('rules.editor.rule_to_edit'), options: [{ value: NEW_RULE, label: t('rules.editor.new_rule') }, ...ids], value, onInput: show }));
    show(value);
  };

  async function validate() {
    const mine = ++seq;
    try {
      const r = await ctx.admin.validateRule(draft.text());
      if (mine !== seq) return;
      draft.setValid(r.ok);
      yaml.setErrors(r.errors.map((/** @type {any} */ e) => e.line));
      status.replaceChildren(ui.Notice({ tone: r.ok ? 'ok' : 'bad', body: r.ok ? t('rules.editor.valid', { n: r.rules }) : t('rules.editor.invalid', { n: r.errors.length }) }), ...(r.ok ? [] : [ui.Bullets(r.errors.map((/** @type {any} */ e) => t('rules.editor.error_line', { line: e.line, message: e.message })))]));
    } catch (e) {
      status.replaceChildren(ui.Notice({ tone: 'warn', body: messageOf(e) }));
    }
  }
  draft.onChange((source) => {
    if (source !== 'editor' && source !== 'form') {
      yaml.set(draft.text());
      syncForm();
    }
    clock().clearTimeout(timer);
    timer = clock().setTimeout(validate, VALIDATE_MS);
  });
  const mode = ui.Segmented({ items: [{ value: 'yaml', label: t('rules.editor.tab_yaml') }, { value: 'form', label: t('rules.editor.tab_form') }], value: 'yaml', onChange(id) {
    yaml.el.hidden = id !== 'yaml';
    formPane.hidden = id !== 'form';
    if (id === 'form') syncForm();
  } });
  const save = async () => {
    const hash = await saveDraft(ctx, draft, baseHash);
    if (hash) baseHash = hash;
    return hash;
  };
  const el = ui.Stack({ gap: 'sm', children: [ui.Heading({ text: t('rules.editor.title'), variant: 'section', action: mode.el }), yaml.el, formPane, status, ui.Stack({ dir: 'row', gap: 'sm', children: [note(t('rules.editor.note')), ui.Cli({ text: 'zaslon policy edit user', onCopy: ctx.copy })] })] });
  validate();
  /** Opens the form on a rule of the file, or on a blank one when `id` is not in it. */
  const editRule = (/** @type {string} */ id) => {
    mode.set('form');
    syncForm(id);
  };
  return { el, validate, save, editRule };
}
