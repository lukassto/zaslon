import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { dropRule, putBlock } from '../lib/policyfile.js';
import { messageOf, note } from './kit.js';

/** Keys, not words: the language can change while the page is open. */
const VERDICT_KEY = (/** @type {string} */ v) => `chip.verdict.${v}`;

/**
 * "Rule from a call": the server drafts one rule from a recorded call. The person picks the verdict, where it applies and how
 * wide it matches. The block goes into the same editor as every other draft, so validation, try, replay and the confirmed
 * save are the ones that exist already. A refused choice removes the block again instead of leaving a stale one.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {ReturnType<typeof import('./rules-state.js').createDraft>} draft
 * @param {{ event: string, onDrafted: (r: any) => Promise<void> | void }} o
 * @returns {{ el: HTMLElement, load: () => Promise<void> }}
 */
export function fromEventCard(ctx, draft, { event, onDrafted }) {
  const body = ui.Stack({ gap: 'sm', children: [ui.Skeleton({ rows: 3 })] });
  const choice = { verdict: '', scope: '', width: '' };
  let placedId = '';
  let seq = 0;

  /** @param {any} r */
  function place(r) {
    const base = placedId ? dropRule(draft.text(), placedId) : draft.text();
    if (r.block) {
      draft.set(putBlock(base, r.block));
      placedId = r.rule_id;
    } else {
      draft.set(base);
      placedId = '';
    }
  }

  /** @param {readonly string[]} values @param {(v: string) => string} label @param {string} current @param {(v: string) => void} pick */
  function segmented(values, label, current, pick) {
    return ui.Segmented({ items: values.map((v) => ({ value: v, label: label(v) })), value: current, onChange: pick }).el;
  }

  /** @param {any} r */
  function paint(r) {
    const choose = (/** @type {'verdict' | 'scope' | 'width'} */ key) => (/** @type {string} */ v) => { choice[key] = v; void load(); };
    const scopeLabel = (/** @type {string} */ v) => (v === 'project' ? t('rules.from.scope.project') : t('rules.from.scope.user'));
    const widthLabel = (/** @type {string} */ v) => t(`rules.from.width.${v}`);
    const rows = /** @type {[string, import('../lib/dom.js').Child][]} */ ([
      [t('rules.from.call'), ui.Text({ text: r.shape || r.tool, mono: true })],
      [t('common.verdict'), segmented(r.verdicts, (v) => t(VERDICT_KEY(v)), r.verdict, choose('verdict'))],
      [t('rules.from.scope'), segmented(r.scopes, scopeLabel, r.scope, choose('scope'))],
    ]);
    if (r.widths.length > 1 || (r.widths.length === 1 && r.block)) rows.push([t('rules.from.width'), r.widths.length > 1 ? segmented(r.widths, widthLabel, r.width, choose('width')) : ui.Text({ text: widthLabel(r.widths[0]) })]);
    if (r.block) rows.push([t('rules.from.matches'), ui.Text({ text: r.match, mono: true })], [t('rules.from.rule_id'), ui.Text({ text: r.rule_id, mono: true })], [t('rules.editor.input.reason'), r.reason]);
    if (r.scope === 'project' && r.project) rows.push([t('rules.from.project'), ui.Text({ text: r.project, mono: true })]);
    body.replaceChildren(
      ui.Facts({ rows }),
      r.refusal ? ui.Notice({ tone: 'warn', title: t('rules.from.refused'), body: r.refusal }) : note(t('rules.from.hint')),
    );
  }

  async function load() {
    const mine = ++seq;
    try {
      const r = await ctx.admin.ruleFromEvent({ event, ...(choice.verdict ? { verdict: choice.verdict } : {}), ...(choice.scope ? { scope: choice.scope } : {}), ...(choice.width ? { width: choice.width } : {}) });
      if (mine !== seq) return;
      Object.assign(choice, { verdict: r.verdict, scope: r.scope, width: r.width });
      place(r);
      paint(r);
      await onDrafted(r);
    } catch (e) {
      if (mine === seq) body.replaceChildren(ui.Notice({ tone: 'bad', title: t('rules.from.failed'), body: messageOf(e) }));
    }
  }

  return { el: ui.Card({ title: t('rules.from.title'), body }), load };
}
