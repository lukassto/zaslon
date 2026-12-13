import { frag } from '../lib/dom.js';
import { ui } from '../index.js';
import { Loaded, note } from './kit.js';

const VERDICTS = ['allow', 'ask', 'deny'];
const LAYERS = ['embedded', 'user'];
const HIT_DAYS = 30;

/** @param {import('../app/context.js').AppContext} ctx @param {any} r @param {any} d @returns {HTMLElement} The numbers under a rule. */
function statsOf(ctx, r, d) {
  const examples = d ? d.examples.match.length + d.examples.not_match.length : 0;
  return ui.Stack({ dir: 'row', gap: 'md', children: [
    frag([ui.Text({ text: String(r.hits), num: true }), ` hits in ${HIT_DAYS} days`]),
    d ? frag([ui.Text({ text: String(examples), num: true }), ' golden examples']) : null,
    ui.Link({ label: 'Open hits in Activity', onClick: () => ctx.go('activity', { rule: r.id }) }),
  ] });
}

/** @param {import('../app/context.js').AppContext} ctx @param {any} r @param {any} d @param {(rule: any) => void} onStart @returns {HTMLElement} What a person can do with the rule. */
function actionsOf(ctx, r, d, onStart) {
  const example = d?.examples.match[0];
  const start = r.locked ? note('Locked: self-protection rules are never editable and never relaxable.') : ui.Button({ label: r.layer === 'embedded' ? 'Copy to user policy as override' : 'Edit', size: 'sm', onClick: () => onStart(r) });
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
    ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Chip({ verdict: r.verdict }), ui.Text({ text: r.id, mono: true, as: 'h3' }), ui.Text({ text: r.locked ? `${r.layer}, locked` : r.layer, tone: 'dim' })] }),
    ui.Text({ as: 'p', text: d?.reason || r.summary }),
    d?.tags.length ? ui.Stack({ dir: 'row', gap: 'xs', children: d.tags.map((/** @type {string} */ t) => ui.Tag(t)) }) : null,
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
    if (!r) return detail.replaceChildren(note('Pick a rule to read what it does.'));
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
    const packs = ['All packs', ...doc.packs.map((/** @type {any} */ p) => p.name)];
    if (!sel) sel = rules[0]?.id ?? '';
    list = ui.Picklist({ items: [], value: sel, mono: true, size: 'lg', empty: 'No rule matches.', metaLabel: `hits, ${HIT_DAYS} d`, onPick: (id) => { sel = id; void paintDetail(); } });
    paintList();
    void paintDetail();
    return ui.Stack({ dir: 'duo', children: [
      ui.Stack({ gap: 'sm', children: [
        ui.Stack({ dir: 'row', children: [ui.Input({ label: 'Filter rules', kind: 'search', placeholder: 'Filter rules', onInput: (v) => { f.q = v.toLowerCase(); paintList(); } })] }),
        ui.Stack({ dir: 'row', gap: 'sm', children: [
          ui.Input({ kind: 'select', label: 'Pack', options: packs, onInput: (v) => { f.pack = v === packs[0] ? '' : v; paintList(); } }),
          ui.Input({ kind: 'select', label: 'Verdict', options: ['All verdicts', ...VERDICTS], onInput: (v) => { f.verdict = VERDICTS.includes(v) ? v : ''; paintList(); } }),
          ui.Input({ kind: 'select', label: 'Layer', options: ['All layers', ...LAYERS], onInput: (v) => { f.layer = LAYERS.includes(v) ? v : ''; paintList(); } }),
        ] }),
        list.el,
      ] }),
      detail,
    ] });
  });
  return { el: box.el };
}
