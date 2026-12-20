import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { FILE_HEAD, upsertRule } from '../lib/policyfile.js';
import { syncParams } from '../lib/urlstate.js';
import { Loaded } from './kit.js';
import { draftPanel } from './rules-draft.js';
import { diffPane } from './rules-diff.js';
import { policyEditor } from './rules-editor.js';
import { fromEventCard } from './rules-from-event.js';
import { rulesBrowser } from './rules-browser.js';
import { rulePage } from './rules-page.js';
import { replayPane } from './rules-replay.js';
import { createDraft } from './rules-state.js';
import { tryBox } from './rules-try.js';
import { VIEWS, firstView, headerOf } from './rules-views.js';

/** Store key that hands a draft from another page (Query) to this one. */
export const DRAFT_KEY = 'rules.draft';
/** The id of the rule a new draft starts with; the form lets the person rename it. */
const NEW_RULE_ID = 'user.my-rule';

/**
 * Rules and policy as three views and a page per rule: the browser, Try (a command with a live verdict, and drafting
 * with an agent) and the policy file (editor, changes, replay). The view is in the route (`?tab=`), a rule's own page
 * in `?open=`. All views share one draft and stay built while the person moves between them, so a rule typed in the
 * editor is still there when it is tried.
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx) {
  const body = Loaded(() => ctx.admin.policy(), (file) => build(ctx, file));
  return { el: body.el };
}

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ text: string, hash: string }} file The saved policy file.
 * @returns {Node}
 */
function build(ctx, file) {
  const handed = ctx.params.draft ? ctx.storage.get(DRAFT_KEY) : null;
  const draft = createDraft(handed || file.text || FILE_HEAD);
  const tryIt = tryBox(ctx, draft);
  const replay = replayPane(ctx, draft);
  const editor = policyEditor(ctx, draft, file);
  const agent = draftPanel(ctx, (text) => { draft.set(text); show('policy'); });
  const start = (/** @type {string} */ id, /** @type {any} */ r) => upsertRule(draft.text(), { id, verdict: r?.verdict ?? 'ask', commands: '', words: '', reason: r ? t('rules.override_reason', { id: r.id }) : '', alternative: '', match: [], notMatch: [] });
  /** Puts a rule of the list into the editor as the person's own copy and opens the policy file on it. */
  const copyIntoEditor = (/** @type {any} */ r) => {
    const id = `user.${r.id.split('.')[1] ?? 'rule'}-local`;
    draft.set(start(id, r));
    show('policy');
    editor.editRule(id);
  };
  const browser = rulesBrowser(ctx, { select: ctx.params.rule, onStart: copyIntoEditor, onOpen: (r) => show('browse', r.id) });
  const actions = { newRule: () => { draft.set(start(NEW_RULE_ID, null)); show('policy'); editor.editRule(NEW_RULE_ID); }, draft: () => void agent.run(), save: () => void editor.save() };

  // A rule made from a recorded call: the draft is in the editor, the try box holds the command and the replay has run.
  const fromCall = ctx.params.from ? fromEventCard(ctx, draft, { event: ctx.params.from, onDrafted: async (r) => {
    if (r.block && r.tool === 'Bash') tryIt.preset(r.match);
    if (!r.block) return;
    await editor.validate();
    await replay.run();
  } }) : null;
  void fromCall?.load();

  const panes = {
    browse: browser.el,
    try: ui.Stack({ gap: 'lg', measure: 'reading', children: [tryIt.el, ui.Stack({ gap: 'sm', children: [ui.Heading({ text: t('rules.card.draft'), variant: 'section' }), agent.el] })] }),
    policy: ui.Stack({ gap: 'lg', children: [fromCall?.el ?? null, ui.Stack({ dir: 'split', children: [editor.el, ui.Stack({ gap: 'lg', children: [diffPane(draft, file.text).el, replay.el] })] })] }),
  };
  const detail = ui.Stack({ children: [] });
  const tabs = ui.Tabs({ items: VIEWS.map((id) => ({ id, label: t(`rules.tab.${id}`) })), value: firstView(ctx.params), onChange: (id) => show(id) });
  const tabRow = ui.Stack({ dir: 'row', gap: 'sm', children: [tabs.el] });
  const host = ui.Stack({ gap: 'lg', children: [tabRow, ...Object.values(panes), detail] });

  /**
   * @param {string} view A tab id.
   * @param {string} [open] The id of a rule to show on its own page.
   */
  function show(view, open = '') {
    syncParams('rules', open ? { open } : { tab: view === 'browse' ? '' : view });
    tabRow.hidden = Boolean(open);
    detail.hidden = !open;
    for (const id of VIEWS) panes[/** @type {'try'} */ (id)].hidden = Boolean(open) || id !== view;
    if (open) {
      detail.replaceChildren(rulePage(ctx, open, { onStart: copyIntoEditor, onBack: () => show('browse'), onHeader: (rule) => ctx.setHeader({ crumb: ui.Link({ label: t('page.rules.title'), onClick: () => show('browse') }), title: rule?.id ?? t('rules.page.missing'), sub: rule?.summary ?? t('rules.page.missing_sub', { id: open }) }) }).el);
      return;
    }
    if (tabs.value() !== view) return tabs.set(view);
    ctx.setHeader(headerOf(view, actions));
    if (view === 'try') queueMicrotask(tryIt.focus);
  }
  show(ctx.params.open ? 'browse' : firstView(ctx.params), ctx.params.open);
  return host;
}
