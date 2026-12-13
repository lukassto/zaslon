/** Search: words resolve to rules first, then the audit rows those rules explain. Group by rule or by session. */
import { clock } from '../lib/clock.js';
import { formatCount } from '../lib/format.js';
import { ui } from '../index.js';
import { entryRow } from '../app/entryrow.js';

const TYPING_DELAY_MS = 150;
const SUGGESTIONS = Object.freeze(['kubernetes secrets', 'force push', 'install', 'deploy prod', '.env']);
const INTRO = 'Search is exact text plus a synonym table. It resolves the question to rules first, then shows the audit rows.';

/**
 * @param {import('../api/types.js').SearchGroup} g
 * @param {'rule' | 'session'} group
 * @param {import('../app/context.js').AppContext} ctx
 */
function groupNode(g, group, ctx) {
  const rows = g.entries.map((e) => entryRow(e, { onOpen: ctx.openEntry }));
  if (group === 'rule' && g.rule) {
    return ui.Searchgroup({ title: g.rule.id, verdict: g.rule.verdict, meta: [g.rule.source], count: `${g.count} entries`, why: g.why, rows, actions: [
      ui.Button({ label: 'Open rule', size: 'sm', onClick: () => ctx.go('rules', { rule: g.key }) }),
      ui.Button({ label: 'All in Activity', size: 'sm', onClick: () => ctx.go('activity', { rule: g.key }) }),
    ] });
  }
  return ui.Searchgroup({ title: g.key, meta: [g.session?.hosts[0] ?? '', g.session?.projects[0] ?? ''], count: `${g.count} entries`, rows });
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
  const input = ui.Input({ kind: 'search', size: 'lg', label: 'Search', value: q, placeholder: 'Search rules, command shapes and reasons, e.g. kubernetes secrets', onInput: (v) => { clock().clearTimeout(typing); typing = clock().setTimeout(() => set(v), TYPING_DELAY_MS); } });
  const seg = ui.Segmented({ value: group, items: [{ value: 'rule', label: 'Group by rule' }, { value: 'session', label: 'Group by session' }], onChange: (v) => { group = /** @type {'rule' | 'session'} */ (v); void run(); } });

  /** @param {string} text */
  function set(text) {
    q = text;
    void run();
  }

  function intro() {
    const chips = ui.Stack({ dir: 'row', gap: 'sm', children: SUGGESTIONS.map((s) => ui.Button({ label: s, size: 'sm', onClick: () => { input.value = s; set(s); } })) });
    return ui.Empty({ text: INTRO, action: chips });
  }

  async function run() {
    const mine = ++serial;
    const result = q.trim() ? await ctx.api.search(q, group) : null;
    if (mine !== serial) return;
    if (!result) return out.replaceChildren(intro());
    if (!result.groups.length && !result.entries) return out.replaceChildren(ui.Empty({ text: `Nothing found for "${q}".` }));
    return out.replaceChildren(ui.Text({ text: `${formatCount(result.rules)} rules, ${formatCount(result.entries)} audit entries`, tone: 'dim', num: true, as: 'p' }), ...result.groups.map((g) => groupNode(g, group, ctx)));
  }

  void run();
  clock().setTimeout(() => input.focus(), 0);
  return {
    el: ui.Stack({ children: [ui.Stack({ dir: 'row', gap: 'snug', align: 'stretch', children: [input, seg.el] }), out] }),
    focusSearch: () => input.focus(),
    destroy: () => clock().clearTimeout(typing),
  };
}
