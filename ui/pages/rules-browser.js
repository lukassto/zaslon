import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { Loaded, note } from './kit.js';
import { richText } from './rich-text.js';

const VERDICTS = ['allow', 'ask', 'deny'];
const LAYERS = ['embedded', 'user'];
const HIT_DAYS = 30;

/** @param {import('../app/context.js').AppContext} ctx @param {any} r @param {any} d @returns {HTMLElement} The numbers under a rule. */
function statsOf(ctx, r, d) {
  const examples = d ? d.examples.match.length + d.examples.not_match.length : 0;
  return ui.Stack({ dir: 'row', gap: 'md', children: [
    richText('rules.browser.hits', { days: HIT_DAYS, count: r.hits }, { hits: ui.Text({ text: String(r.hits), num: true }) }),
    d ? richText('rules.browser.golden_examples', { count: examples }, { n: ui.Text({ text: String(examples), num: true }) }) : null,
    ui.Link({ label: t('rules.browser.open_hits'), onClick: () => ctx.go('activity', { rule: r.id }) }),
  ] });
}

/** @param {import('../app/context.js').AppContext} ctx @param {any} r @param {any} d @param {(rule: any) => void} onStart @returns {HTMLElement} What a person can do with the rule. */
function actionsOf(ctx, r, d, onStart) {
  const example = d?.examples.match[0];
  const start = r.locked ? note(t('rules.browser.locked')) : ui.Button({ label: r.layer === 'embedded' ? t('rules.browser.copy_override') : t('common.edit'), size: 'sm', onClick: () => onStart(r) });
  return ui.Stack({ dir: 'row', gap: 'sm', children: [start, example ? ui.Cli({ text: `zaslon try ${JSON.stringify(example)}`, onCopy: ctx.copy }) : null] });
}

/**
 * What a rule is: what it does, the rule as written, how often it decided and the golden examples. The numbers come from
 * the audit index, the text from the policy file the rule is written in.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {any} r The row of the rule list.
 * @param {any} d The detail of the rule, or null while it loads.
 * @param {(rule: any) => void} onStart
 */
function detailOf(ctx, r, d, onStart) {
  return ui.Stack({ gap: 'sm', children: [
    ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Chip({ verdict: r.verdict }), ui.Text({ text: r.id, mono: true, as: 'h3' }), ui.Text({ text: r.locked ? t('rules.browser.layer_locked', { layer: r.layer }) : r.layer, tone: 'dim' })] }),
    ui.Text({ as: 'p', text: d?.reason || r.summary }),
    d?.tags.length ? ui.Stack({ dir: 'row', gap: 'xs', children: d.tags.map((/** @type {string} */ tag) => ui.Tag(tag)) }) : null,
    d?.yaml ? ui.Codeblock({ text: d.yaml, variant: 'card' }) : null,
    statsOf(ctx, r, d),
    actionsOf(ctx, r, d, onStart),
  ] });
}

/**
 * The rule browser: filter, pick a rule, read what it does, start a user rule from it.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ select?: string, onStart: (rule: any) => void }} options
 */
export function rulesBrowser(ctx, { select, onStart }) {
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
    detail.replaceChildren(detailOf(ctx, r, null, onStart));
    try {
      const d = await ctx.admin.ruleDetail(r.id);
      if (mine === serial) detail.replaceChildren(detailOf(ctx, r, d, onStart));
    } catch {
      // The summary stays; the rule text is a convenience.
    }
  }
  const paintList = () => list?.set(visible().map((r) => ({ id: r.id, label: r.id, lead: ui.Chip({ verdict: r.verdict }), aux: r.layer === 'embedded' ? '' : r.layer, meta: String(r.hits) })));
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
          ui.Input({ kind: 'select', label: t('rules.browser.layer'), options: [{ value: '', label: t('rules.browser.all_layers') }, ...LAYERS], onInput: (v) => { f.layer = LAYERS.includes(v) ? v : ''; paintList(); } }),
        ] }),
        list.el,
      ] }),
      detail,
    ] });
  });
  return { el: box.el };
}
