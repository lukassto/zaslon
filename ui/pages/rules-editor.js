import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { readRule, splitRules, upsertRule } from '../lib/policyfile.js';
import { saveDraft } from './rules-save.js';
import { messageOf, note } from './kit.js';

const VALIDATE_MS = 250;
const NEW_RULE = '(new rule)';
const BLANK = Object.freeze({ id: 'user.my-rule', verdict: 'ask', commands: '', words: '', reason: '', alternative: '', match: [], notMatch: [] });

/** The form fields of one rule, as inputs bound to one callback. */
function ruleForm(/** @type {(f: import('../lib/policyfile.js').RuleFields) => void} */ onChange) {
  const lines = (/** @type {string} */ v) => v.split('\n').map((x) => x.trim()).filter(Boolean);
  const mk = (/** @type {string} */ label, /** @type {object} */ extra = {}) => ui.Input({ label, onInput: () => onChange(read()), ...extra });
  const f = {
    id: mk('Rule id'), verdict: mk('Verdict', { kind: 'select', options: ['allow', 'ask', 'deny'] }), commands: mk('Commands, comma separated'), words: mk('Words, comma separated'),
    reason: mk('Reason'), alternative: mk('Allowed instead (optional)'), match: mk('Examples that match, one per line', { kind: 'textarea' }), notMatch: mk('Examples that must not match, one per line', { kind: 'textarea' }),
  };
  const read = () => ({ id: f.id.value, verdict: f.verdict.value, commands: f.commands.value, words: f.words.value, reason: f.reason.value, alternative: f.alternative.value, match: lines(f.match.value), notMatch: lines(f.notMatch.value) });
  const fields = [['Rule id', f.id], ['Verdict', f.verdict], ['Commands', f.commands], ['Words', f.words], ['Reason', f.reason], ['Allowed instead', f.alternative], ['Examples that match (one per line)', f.match], ['Examples that must not match', f.notMatch]];
  return {
    el: ui.Stack({ dir: 'split', children: fields.map(([label, control]) => ui.Field({ label: /** @type {string} */ (label), control: /** @type {Node} */ (control) })) }),
    fill(/** @type {import('../lib/policyfile.js').RuleFields} */ r) {
      f.id.value = r.id; f.verdict.value = r.verdict; f.commands.value = r.commands; f.words.value = r.words; f.reason.value = r.reason; f.alternative.value = r.alternative;
      f.match.value = r.match.join('\n'); f.notMatch.value = r.notMatch.join('\n');
    },
  };
}

/**
 * The policy editor: the file as YAML or one rule as a form, validated by the server as you type, saved with confirmation.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {ReturnType<typeof import('./rules-state.js').createDraft>} draft
 * @param {{ text: string, hash: string }} file The saved policy file.
 */
export function editorCard(ctx, draft, file) {
  let baseHash = file.hash;
  let seq = 0;
  /** @type {unknown} */
  let timer;
  const status = ui.Stack({ gap: 'sm', children: [] });
  const yaml = ui.Editor({ kind: 'yaml', label: 'Policy YAML', value: draft.text(), rows: 14, onInput: (t) => draft.set(t, 'editor') });
  const pickHost = ui.Stack({ children: [] });
  const form = ruleForm((r) => {
    const next = upsertRule(draft.text(), r);
    draft.set(next, 'form');
    yaml.set(next);
  });
  const formPane = ui.Stack({ gap: 'sm', children: [ui.Field({ label: 'Rule in this file', control: pickHost }), form.el] });
  formPane.hidden = true;
  const show = (/** @type {string} */ id) => form.fill(id === NEW_RULE ? BLANK : readRule(splitRules(draft.text()).blocks.find((b) => b.id === id)?.text ?? ''));
  const syncForm = (/** @type {string} */ id = '') => {
    const ids = splitRules(draft.text()).blocks.map((b) => b.id);
    const value = ids.includes(id) ? id : (ids[0] ?? NEW_RULE);
    pickHost.replaceChildren(ui.Input({ kind: 'select', label: 'Rule to edit', options: [NEW_RULE, ...ids], value, onInput: show }));
    show(value);
  };

  async function validate() {
    const mine = ++seq;
    try {
      const r = await ctx.admin.validateRule(draft.text());
      if (mine !== seq) return;
      draft.setValid(r.ok);
      yaml.setErrors(r.errors.map((/** @type {any} */ e) => e.line));
      status.replaceChildren(ui.Notice({ tone: r.ok ? 'ok' : 'bad', body: r.ok ? `Valid. ${r.rules} rule${r.rules === 1 ? '' : 's'} in the file.` : `${r.errors.length} error${r.errors.length > 1 ? 's' : ''}: cannot save` }), ...(r.ok ? [] : [ui.Bullets(r.errors.map((/** @type {any} */ e) => `line ${e.line}: ${e.message}`))]));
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
  const tabs = ui.Tabs({ value: 'yaml', items: [{ id: 'yaml', label: 'YAML' }, { id: 'form', label: 'Form' }], onChange(id) {
    yaml.el.hidden = id !== 'yaml';
    formPane.hidden = id !== 'form';
    if (id === 'form') syncForm();
  } });
  const save = async () => {
    const hash = await saveDraft(ctx, draft, baseHash);
    if (hash) baseHash = hash;
  };
  const actions = ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Cli({ text: 'zaslon policy edit user', onCopy: ctx.copy }), ui.Button({ label: 'Save policy...', variant: 'primary', size: 'sm', write: true, onClick: save })] });
  const el = ui.Card({ title: 'Editor', actions, body: ui.Stack({ gap: 'sm', children: [ui.Stack({ dir: 'row', gap: 'sm', children: [tabs.el] }), yaml.el, formPane, status, note('Saving needs Enable changes and a confirmation. Previous versions are kept.')] }) });
  validate();
  return { el, validate };
}
