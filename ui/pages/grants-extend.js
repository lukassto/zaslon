/** Extend a grant: from its current end, never past the longest lifetime counted from now. */
import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { t } from '../lib/i18n.js';
import { messageOf } from './kit.js';
import { hint } from './grants-fields.js';
import { PRESETS, leftText, whenText } from './grants-text.js';

const SECOND_MS = 1000;
const DEFAULT_ADD = '2h';

/** @param {any} g @param {number} add Seconds. @param {number} maxSeconds @returns {{ end: number, capped: boolean, ok: boolean }} The new end. */
export function extendedEnd(g, add, maxSeconds) {
  const now = clock().now();
  const end = Date.parse(g.expires);
  const wanted = end + add * SECOND_MS;
  const limit = now + maxSeconds * SECOND_MS;
  return { end: Math.min(wanted, limit), capped: wanted > limit, ok: Math.min(wanted, limit) > end };
}

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @param {any} g The grant to extend.
 * @param {number} maxSeconds
 * @returns {Promise<{ until: string, undoSeconds: number } | null>} What the server did, or null.
 */
export async function extendGrant(ctx, g, maxSeconds) {
  if (!ctx.guard.quick()) return null;
  let add = PRESETS.find(([id]) => id === DEFAULT_ADD)?.[1] ?? 0;
  const line = ui.Stack({ gap: 'none', children: [] });
  const paint = () => {
    const r = extendedEnd(g, add, maxSeconds);
    line.replaceChildren(hint(r.ok ? t('grants.extend.new_end', { when: whenText(r.end, clock().now()), capped: r.capped ? 'yes' : 'no' }) : t('grants.extend.at_limit'), r.ok ? 'note' : 'warn'));
    dialog.refresh();
  };
  const choice = ui.Segmented({ value: String(add), items: PRESETS.map(([id, s]) => ({ value: String(s), label: t('grants.extend.add', { preset: t(`grants.preset.${id}`, { s }) }) })), onChange: (v) => { add = Number(v); paint(); } });
  const end = Date.parse(g.expires);
  const extra = ui.Stack({ gap: 'sm', children: [
    ui.Text({ text: t('grants.extend.ends', { when: whenText(end, clock().now()), left: leftText(end - clock().now()) }), as: 'p' }),
    ui.Stack({ gap: 'xs', children: [ui.Text({ text: t('grants.extend.add_label'), tone: 'dim' }), choice.el, ui.Text({ text: t('grants.extend.note'), tone: 'dim', as: 'p' })] }),
    line,
  ] });
  const dialog = ctx.guard.prepare({ title: t('grants.extend.title', { folder: g.scope }), extra, cta: t('grants.extend.cta'), ready: () => extendedEnd(g, add, maxSeconds).ok });
  paint();
  if (!(await dialog.show())) return null;
  try {
    const res = await ctx.admin.extendGrant(g.id, add);
    ctx.onWrite?.();
    return { until: whenText(Date.parse(res.grant.expires), clock().now()), undoSeconds: add };
  } catch (e) {
    ctx.toast(t('grants.toast.extend_failed', { message: messageOf(e) }), { kind: 'warn' });
    return null;
  }
}
