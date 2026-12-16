/** Search: words resolve to rules first, then the audit rows those rules explain. Group by rule or by session. */
import { clock } from '../lib/clock.js';
import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { entryRow } from '../app/entryrow.js';

const TYPING_DELAY_MS = 150;
/**
 * The label of a suggestion follows the language, the query does not: the synonym table that the server searches with
 * is English, so a chip in any language runs the English term.
 */
const SUGGESTIONS = Object.freeze([
  { key: 'kubernetes_secrets', words: ['kubernetes', 'secrets'] },
  { key: 'force_push', words: ['force', 'push'] },
  { key: 'install', words: ['install'] },
  { key: 'deploy_prod', words: ['deploy', 'prod'] },
  { key: 'dotenv', words: ['.env'] },
]);

/**
 * @param {import('../api/types.js').SearchGroup} g
 * @param {'rule' | 'session'} group
 * @param {import('../app/context.js').AppContext} ctx
 */
function groupNode(g, group, ctx) {
  const rows = g.entries.map((e) => entryRow(e, { onOpen: ctx.openEntry }));
  if (group === 'rule' && g.rule) {
    return ui.Searchgroup({ title: g.rule.id, verdict: g.rule.verdict, meta: [g.rule.source], count: t('search.entries', { n: g.count }), why: g.why, rows, actions: [
      ui.Button({ label: t('search.open_rule'), size: 'sm', onClick: () => ctx.go('rules', { rule: g.key }) }),
      ui.Button({ label: t('search.all_in_activity'), size: 'sm', onClick: () => ctx.go('activity', { rule: g.key }) }),
    ] });
  }
  return ui.Searchgroup({ title: g.key, meta: [g.session?.hosts[0] ?? '', g.session?.projects[0] ?? ''], count: t('search.entries', { n: g.count }), rows });
}

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx) {
  let group = /** @type {'rule' | 'session'} */ ('rule');
  let q = ctx.params.q ?? '';
  let serial = 0;
  /** @type {unknown} */ let typing = null;
  const out = ui.Stack({ gap: 'sm', children: [] });
  const input = ui.Input({ kind: 'search', size: 'lg', label: t('search.label'), value: q, placeholder: t('search.placeholder'), onInput: (v) => { clock().clearTimeout(typing); typing = clock().setTimeout(() => set(v), TYPING_DELAY_MS); } });
  const seg = ui.Segmented({ value: group, items: [{ value: 'rule', label: t('search.group_rule') }, { value: 'session', label: t('search.group_session') }], onChange: (v) => { group = /** @type {'rule' | 'session'} */ (v); void run(); } });

  /** @param {string} text */
  function set(text) {
    q = text;
    void run();
  }

  function intro() {
    const chips = ui.Stack({ dir: 'row', gap: 'sm', children: SUGGESTIONS.map((s) => ui.Button({ label: t(`search.suggestion.${s.key}`), size: 'sm', onClick: () => { input.value = s.words.join(' '); set(input.value); } })) });
    return ui.Empty({ text: t('search.intro'), action: chips });
  }

  async function run() {
    const mine = ++serial;
    const result = q.trim() ? await ctx.api.search(q, group) : null;
    if (mine !== serial) return;
    if (!result) return out.replaceChildren(intro());
    if (!result.groups.length && !result.entries) return out.replaceChildren(ui.Empty({ text: t('search.nothing', { q }) }));
    return out.replaceChildren(ui.Text({ text: t('search.summary', { rules: result.rules, entries: result.entries }), tone: 'dim', num: true, as: 'p' }), ...result.groups.map((g) => groupNode(g, group, ctx)));
  }

  void run();
  clock().setTimeout(() => input.focus(), 0);
  return {
    el: ui.Stack({ children: [ui.Stack({ dir: 'row', gap: 'snug', align: 'stretch', children: [input, seg.el] }), out] }),
    focusSearch: () => input.focus(),
    destroy: () => clock().clearTimeout(typing),
  };
}
