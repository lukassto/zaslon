/** Search: words resolve to rules first, then the audit rows those rules explain. Group by rule or by session. */
import { clock } from '../lib/clock.js';
import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { entryRow } from '../app/entryrow.js';
import { AUTO_LOAD_CAP } from './activity-model.js';
import { createPager } from './activity-pager.js';
import { createAutoLoad, footOf } from './pager-foot.js';
import { createProjectFilter } from './project-filter.js';
import { SEARCH_EXAMPLES } from './search-config.js';
import { syncParams } from '../lib/urlstate.js';

const TYPING_DELAY_MS = 150;

/** The words below the groups: they name groups. A function, so they follow the language. */
const footWords = () => ({
  cap: (/** @type {number} */ n) => t('search.cap.note', { n }),
  capMore: t('search.cap.more'),
  more: (/** @type {number} */ n) => t('search.show_more', { n }),
  end: (/** @type {number} */ n) => t('search.end', { n }),
});

/** @param {import('../api/types.js').SearchGroup} g @returns {Node[]} The words that matched the rule as chips; a synonym says which typed word it stands for. */
const matchedOf = (g) => g.matched.map((m) => ui.Tag(m.via ? t('search.why.via', { term: m.term, via: m.via }) : m.term));

/**
 * @param {import('../api/types.js').SearchGroup} g
 * @param {'rule' | 'session'} group
 * @param {import('../app/context.js').AppContext} ctx
 */
function groupNode(g, group, ctx) {
  const rows = g.entries.map((e) => entryRow(e, { onOpen: ctx.openEntry, dated: true }));
  if (group === 'rule' && g.rule) {
    return ui.Searchgroup({ title: g.rule.id, verdict: g.rule.verdict, meta: [g.rule.source], count: t('search.entries', { n: g.count }), why: g.rule.summary, matched: matchedOf(g), matchedLabel: t('search.matched'), rows, shown: g.entries.length < g.count ? t('search.showing', { n: g.entries.length, total: g.count }) : undefined, actions: [
      ui.Button({ label: t('search.open_rule'), size: 'sm', onClick: () => ctx.go('rules', { rule: g.key }) }),
      ui.Button({ label: t('search.all_in_activity'), size: 'sm', onClick: () => ctx.go('activity', { rule: g.key }) }),
    ] });
  }
  return ui.Searchgroup({ title: g.key, meta: [g.session?.hosts[0] ?? '', g.session?.projects[0] ?? ''], count: t('search.entries', { n: g.count }), rows });
}

/** @param {(words: string) => void} pick @returns {HTMLElement} The example queries as chips. */
const examples = (pick) => ui.Stack({ dir: 'row', gap: 'sm', children: SEARCH_EXAMPLES.suggestions.map((s) => ui.Button({ label: t(`search.suggestion.${s.key}`), size: 'sm', onClick: () => pick(s.words.join(' ')) })) });

/** @param {(words: string) => void} pick @returns {HTMLElement} What shows before anything is searched: the way it works and a few starting points. */
const intro = (pick) => ui.Empty({ text: t('search.intro'), action: examples(pick) });

/** @param {string} q @param {(words: string) => void} pick @returns {HTMLElement} A search without a result: what to try next, with the same starting points. */
const nothing = (q, pick) => ui.Empty({ text: t('search.nothing', { q }), action: ui.Stack({ gap: 'sm', children: [ui.Text({ text: t('search.nothing.hint', { rule: SEARCH_EXAMPLES.ruleId }), tone: 'dim' }), examples(pick)] }) });

/** @param {...Node} parts @returns {HTMLElement} The search field, the project choice and the grouping side by side. */
const toolbar = (...parts) => ui.Stack({ dir: 'row', gap: 'snug', align: 'stretch', children: parts });

/** @param {number} rules @param {readonly import('../api/types.js').SearchGroup[]} loaded @returns {HTMLElement} */
const summary = (rules, loaded) => ui.Text({ text: t('search.summary', { rules, entries: loaded.reduce((n, g) => n + g.count, 0) }), tone: 'dim', num: true, as: 'p' });

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ autoLoadCap?: number }} [options] The group count after which loading needs a click; tests lower it.
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx, { autoLoadCap = AUTO_LOAD_CAP } = {}) {
  let group = /** @type {'rule' | 'session'} */ ('rule');
  let [q, project] = [ctx.params.q ?? '', ctx.params.project ?? ''];
  /** @type {unknown} */ let typing = null;
  let [epoch, shown] = [-1, 0];
  const [head, groupsEl, foot] = [ui.Stack({ gap: 'sm', children: [] }), ui.Stack({ gap: 'sm', children: [] }), ui.Stack({ children: [] })];
  const out = ui.Stack({ gap: 'sm', children: [head, groupsEl, foot] });
  const input = ui.Input({ kind: 'search', size: 'lg', label: t('search.label'), value: q, placeholder: t('search.placeholder'), onInput: (v) => { clock().clearTimeout(typing); typing = clock().setTimeout(() => set(v), TYPING_DELAY_MS); } });
  const seg = ui.Segmented({ value: group, items: [{ value: 'rule', label: t('search.group_rule') }, { value: 'session', label: t('search.group_session') }], onChange: (v) => { group = /** @type {'rule' | 'session'} */ (v); void run(); } });
  const pager = createPager({
    fetchPage: async (cursor) => {
      const r = await ctx.api.search(q, group, { cursor, project });
      return { rows: r.groups, total: r.total, next: r.next, rules: r.rules };
    },
    keyOf: (g) => g.key,
    onChange: paint,
  });
  const auto = createAutoLoad({ pager, cap: autoLoadCap });
  auto.watch(foot);
  const filter = createProjectFilter(ctx, { value: project, onChange: (v) => set(q, v) });

  /** @param {string} words A chip fills the field and runs the search. */
  const pick = (words) => { input.value = words; set(words); };

  /** @param {string} text @param {string} [within] */
  function set(text, within = project) {
    [q, project] = [text, within];
    syncParams('search', { q, project });
    void run();
  }

  /**
   * @param {import('./activity-pager.js').PagerState<import('../api/types.js').SearchGroup>} s
   * @param {{ rules: number } | null} result The page that was just applied, if any.
   */
  function paint(s, result) {
    if (result && s.epoch !== epoch) {
      epoch = s.epoch;
      shown = 0;
      groupsEl.replaceChildren();
      head.replaceChildren(s.rows.length ? summary(result.rules, s.rows) : nothing(q, pick));
    }
    if (result) {
      groupsEl.append(...s.rows.slice(shown).map((g) => groupNode(g, group, ctx)));
      shown = s.rows.length;
      if (s.rows.length) head.replaceChildren(summary(result.rules, s.rows));
    }
    foot.replaceChildren(...[s.rows.length || s.status === 'error' ? footOf(s, { observed: auto.observed, cap: autoLoadCap, more: () => void pager.more(), retry: () => void pager.retry() }, footWords()) : null].filter((n) => n !== null));
    auto.refresh();
  }

  async function run() {
    if (!q.trim()) {
      pager.dispose();
      shown = 0;
      epoch = -1;
      groupsEl.replaceChildren();
      foot.replaceChildren();
      head.replaceChildren(intro(pick));
      return;
    }
    await pager.reset();
  }

  void run();
  clock().setTimeout(() => input.focus(), 0);
  return {
    el: ui.Stack({ children: [toolbar(input, filter.el, seg.el), out] }),
    focusSearch: () => input.focus(),
    destroy: () => { clock().clearTimeout(typing); pager.dispose(); auto.dispose(); },
  };
}
