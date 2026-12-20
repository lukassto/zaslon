import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { note } from './kit.js';
import { richText } from './rich-text.js';

export const HIT_DAYS = 30;

/**
 * @typedef {object} DetailActions
 * @property {(rule: any) => void} onStart Starts a user rule from this one, in the policy file.
 * @property {(rule: any) => void} [onOpen] Opens the rule's own page; left out on that page.
 */

/** @param {any} r A row of the rule list. @returns {boolean} Whether the rule ships with Zaslon. */
export const isBuiltIn = (r) => r.layer === 'embedded';

/** @param {any} r @returns {string} The origin of a rule in plain words, as a short label. */
export const originLabel = (r) => t(isBuiltIn(r) ? 'rules.browser.origin_builtin' : 'rules.browser.origin_user');

/** @param {string} title @param {...(Node | null)} body @returns {HTMLElement} One titled part of the detail. */
const part = (title, ...body) => ui.Stack({ gap: 'xs', children: [ui.Text({ text: title, tone: 'dim', as: 'p' }), ...body] });

/** @param {any} d @returns {HTMLElement} The example commands, each marked as applying or not. */
function whenOf(d) {
  const rows = d ? [...d.examples.match.map((/** @type {string} */ c) => [c, true]), ...d.examples.not_match.map((/** @type {string} */ c) => [c, false])] : [];
  if (!rows.length) return note(t('rules.detail.no_examples'));
  return ui.Stack({ gap: 'xs', children: rows.map(([command, hit]) => ui.Stack({ dir: 'row', gap: 'sm', children: [
    ui.Text({ text: t(hit ? 'rules.detail.matches' : 'rules.detail.not_matches'), tone: hit ? 'ok' : 'dim' }),
    ui.Text({ text: `$ ${command}`, mono: true }),
  ] })) });
}

/** @param {import('../app/context.js').AppContext} ctx @param {any} r @param {any} d @param {DetailActions} o @returns {HTMLElement} What a person can do with the rule. */
function actionsOf(ctx, r, d, { onStart, onOpen }) {
  if (r.locked) return note(t('rules.browser.locked'));
  const example = d?.examples.match[0];
  return ui.Stack({ gap: 'xs', children: [
    ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Button({ label: isBuiltIn(r) ? t('rules.browser.copy_override') : t('common.edit'), size: 'sm', onClick: () => onStart(r) }), onOpen ? ui.Button({ label: t('rules.detail.open_page'), variant: 'ghost', size: 'sm', onClick: () => onOpen(r) }) : null, example ? ui.Cli({ text: `zaslon try ${JSON.stringify(example)}`, onCopy: ctx.copy }) : null] }),
    note(t(isBuiltIn(r) ? 'rules.detail.copy_hint' : 'rules.detail.edit_hint')),
  ] });
}

/**
 * What a rule is, in plain sections: what it does, what happens, when it applies, where it comes from and how often it
 * decided. The rule text as written (YAML, match pattern) is secondary and sits in a collapsed section.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {any} r The row of the rule list.
 * @param {any} d The detail of the rule, or null while it loads.
 * @param {DetailActions} actions
 * @returns {HTMLElement}
 */
export function ruleDetail(ctx, r, d, actions) {
  const technical = d?.yaml ? ui.Section({ title: t('rules.detail.technical'), summary: t('rules.detail.technical_summary'), body: ui.Stack({ gap: 'sm', children: [
    d.tags.length ? ui.Stack({ dir: 'row', gap: 'xs', children: d.tags.map((/** @type {string} */ tag) => ui.Tag(tag)) }) : null,
    ui.Codeblock({ text: d.yaml, variant: 'card' }),
  ] }) }).el : null;
  return ui.Stack({ gap: 'md', children: [
    ui.Stack({ dir: 'row', gap: 'sm', children: [ui.Chip({ verdict: r.verdict }), ui.Text({ text: r.id, mono: true, as: 'h3' })] }),
    part(t('rules.detail.what'), ui.Text({ as: 'p', text: d?.reason || r.summary })),
    part(t('rules.detail.happens'), ui.Text({ as: 'p', text: t('rules.detail.verdict', { kind: r.verdict }) })),
    part(t('rules.detail.when'), whenOf(d)),
    part(t('rules.detail.origin'), ui.Text({ as: 'p', text: t(isBuiltIn(r) ? 'rules.detail.origin_builtin' : 'rules.detail.origin_user') })),
    part(t('rules.detail.hits'), ui.Stack({ dir: 'row', gap: 'md', children: [
      richText('rules.browser.hits', { days: HIT_DAYS, count: r.hits }, { hits: ui.Text({ text: String(r.hits), num: true }) }),
      ui.Link({ label: t('rules.browser.open_hits'), onClick: () => ctx.go('activity', { rule: r.id }) }),
    ] })),
    actionsOf(ctx, r, d, actions),
    technical,
  ] });
}
