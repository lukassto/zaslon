import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { Loaded, note } from './kit.js';
import { HIT_DAYS, isBuiltIn, originLabel, ruleDetail } from './rules-detail.js';

const VERDICTS = ['allow', 'ask', 'deny'];
/** The origin filter keeps the layer values the server sends and shows them as plain words. */
const LAYERS = ['embedded', 'user'];

/**
 * The rule browser: filter, pick a rule, read what it does, start a user rule from it.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ select?: string, onStart: (rule: any) => void, onOpen: (rule: any) => void }} options
 */
export function rulesBrowser(ctx, { select, onStart, onOpen }) {
  const f = { q: '', pack: '', verdict: '', layer: '' };
  /** @type {any[]} */
  let rules = [];
  let sel = select ?? '';
  let serial = 0;
  const detail = ui.Stack({ gap: 'sm', children: [] });
  /** @type {ReturnType<typeof ui.Picklist> | null} */
  let list = null;
  const visible = () => rules.filter((r) => (!f.q || `${r.id} ${r.summary}`.toLowerCase().includes(f.q)) && (!f.pack || r.pack === f.pack) && (!f.verdict || r.verdict === f.verdict) && (!f.layer || r.layer === f.layer));
  async function paintDetail() {
    const r = rules.find((x) => x.id === sel);
    if (!r) return detail.replaceChildren(note(t('rules.browser.pick')));
    const mine = ++serial;
    detail.replaceChildren(ruleDetail(ctx, r, null, { onStart, onOpen }));
    try {
      const d = await ctx.admin.ruleDetail(r.id);
      if (mine === serial) detail.replaceChildren(ruleDetail(ctx, r, d, { onStart, onOpen }));
    } catch {
      // The summary stays; the rule text is a convenience.
    }
  }
  const paintList = () => list?.set(visible().map((r) => ({ id: r.id, label: r.id, lead: ui.Chip({ verdict: r.verdict }), aux: isBuiltIn(r) ? '' : originLabel(r), meta: String(r.hits) })));
  const box = Loaded(() => ctx.admin.rules(), (doc) => {
    rules = doc.rules;
    const packs = [{ value: '', label: t('rules.browser.all_packs') }, ...doc.packs.map((/** @type {any} */ p) => p.name)];
    if (!sel) sel = rules[0]?.id ?? '';
    list = ui.Picklist({ items: [], value: sel, mono: true, size: 'lg', empty: t('rules.browser.empty'), metaLabel: t('rules.browser.hits_column', { days: HIT_DAYS }), onPick: (id) => { sel = id; void paintDetail(); } });
    paintList();
    void paintDetail();
    return ui.Stack({ dir: 'duo', children: [
      ui.Stack({ gap: 'sm', children: [
        ui.Stack({ dir: 'row', children: [ui.Input({ label: t('rules.browser.filter'), kind: 'search', placeholder: t('rules.browser.filter'), onInput: (v) => { f.q = v.toLowerCase(); paintList(); } })] }),
        ui.Stack({ dir: 'row', gap: 'sm', children: [
          ui.Input({ kind: 'select', label: t('rules.browser.pack'), options: packs, onInput: (v) => { f.pack = v; paintList(); } }),
          ui.Input({ kind: 'select', label: t('common.verdict'), options: [{ value: '', label: t('rules.browser.all_verdicts') }, ...VERDICTS], onInput: (v) => { f.verdict = VERDICTS.includes(v) ? v : ''; paintList(); } }),
          ui.Input({ kind: 'select', label: t('rules.browser.origin'), options: [{ value: '', label: t('rules.browser.all_origins') }, { value: 'embedded', label: t('rules.browser.origin_builtin') }, { value: 'user', label: t('rules.browser.origin_user') }], onInput: (v) => { f.layer = LAYERS.includes(v) ? v : ''; paintList(); } }),
        ] }),
        note(t('rules.browser.origin_hint')),
        list.el,
      ] }),
      detail,
    ] });
  });
  return { el: box.el };
}
