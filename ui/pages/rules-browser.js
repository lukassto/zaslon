import { ui } from '../index.js';
import { Loaded, note } from './kit.js';

const VERDICTS = ['allow', 'ask', 'deny'];

/**
 * The rule browser: filter, pick a rule, read what it does, start a user rule from it.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ select?: string, onStart: (rule: any) => void }} options
 */
export function rulesBrowser(ctx, { select, onStart }) {
  const f = { q: '', pack: '', verdict: '' };
  /** @type {any[]} */
  let rules = [];
  let sel = select ?? '';
  const detail = ui.Stack({ gap: 'sm', children: [] });
  /** @type {ReturnType<typeof ui.Picklist> | null} */
  let list = null;
  const visible = () => rules.filter((r) => (!f.q || `${r.id} ${r.summary}`.toLowerCase().includes(f.q)) && (!f.pack || r.pack === f.pack) && (!f.verdict || r.verdict === f.verdict));
  const paintDetail = () => {
    const r = rules.find((x) => x.id === sel);
    if (!r) return detail.replaceChildren(note('Pick a rule to read what it does.'));
    detail.replaceChildren(
      ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Chip({ verdict: r.verdict }), ui.Text({ text: r.id, mono: true }), ui.Tag(r.source)] }),
      ui.Text({ as: 'p', text: r.summary }),
      ui.Facts({ rows: [['Pack', r.pack], ['Source', r.source]] }),
      ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Button({ label: r.source === 'user' ? 'Edit' : 'Start a user rule from this', size: 'sm', onClick: () => onStart(r) }), ui.Cli({ text: `zaslon explain-rule ${r.id}`, onCopy: ctx.copy })] }),
    );
  };
  const paintList = () => list?.set(visible().map((r) => ({ id: r.id, label: r.id, lead: ui.Chip({ verdict: r.verdict }), aux: r.source === 'builtin' ? '' : r.source })));
  const box = Loaded(() => ctx.admin.rules(), (doc) => {
    rules = doc.rules;
    const packs = ['All packs', ...doc.packs.map((/** @type {any} */ p) => p.name)];
    list = ui.Picklist({ items: [], value: sel, mono: true, empty: 'No rule matches.', onPick: (id) => { sel = id; paintDetail(); } });
    paintList();
    paintDetail();
    return ui.Stack({ dir: 'split', children: [
      ui.Stack({ gap: 'sm', children: [
        ui.Stack({ dir: 'row', gap: 'sm', children: [
          ui.Input({ label: 'Filter rules', placeholder: 'Filter rules', onInput: (v) => { f.q = v.toLowerCase(); paintList(); } }),
          ui.Input({ kind: 'select', size: 'sm', label: 'Pack', options: packs, onInput: (v) => { f.pack = v === packs[0] ? '' : v; paintList(); } }),
          ui.Input({ kind: 'select', size: 'sm', label: 'Verdict', options: ['All verdicts', ...VERDICTS], onInput: (v) => { f.verdict = VERDICTS.includes(v) ? v : ''; paintList(); } }),
        ] }),
        list.el,
      ] }),
      detail,
    ] });
  });
  return { el: box.el };
}
