import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { Loaded } from './kit.js';
import { ruleDetail } from './rules-detail.js';

/**
 * The page of one rule: the same sections as the detail beside the list, with room to read the examples. It looks the
 * rule up in the list, because the list is where the server says which rules exist.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {string} id
 * @param {{ onStart: (rule: any) => void, onHeader: (rule: any | null) => void, onBack: () => void }} o `onHeader` gets the rule, or null when there is none with this id.
 * @returns {{ el: HTMLElement }}
 */
export function rulePage(ctx, id, { onStart, onHeader, onBack }) {
  const body = Loaded(async () => {
    const doc = await ctx.admin.rules();
    const rule = doc.rules.find((/** @type {any} */ r) => r.id === id);
    return { rule, detail: rule ? await ctx.admin.ruleDetail(id).catch(() => null) : null };
  }, ({ rule, detail }) => {
    onHeader(rule ?? null);
    if (rule) return ruleDetail(ctx, rule, detail, { onStart });
    return ui.Empty({ text: t('rules.page.missing_body'), action: ui.Button({ label: t('rules.page.browse'), onClick: onBack }) });
  });
  return { el: body.el };
}
