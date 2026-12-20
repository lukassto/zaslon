import { t } from '../lib/i18n.js';
import { messageOf } from './kit.js';

/**
 * The save of a settings form: it lists what changed, asks through Enable changes and a confirmation, writes, and says
 * "Saved". Every write of Settings goes through here or through the same `guard.ask`, because a setting that changes
 * how the guard behaves must not change without a person saying so.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {string} title
 * @param {(changes: Record<string, { from: string, to: string }>) => Record<string, unknown>} body The settings document for the changes.
 * @param {(changes: Record<string, { from: string, to: string }>) => void} [after] Runs once the save went through.
 * @returns {(changes: Record<string, { from: string, to: string }>) => Promise<boolean>}
 */
export const saver = (ctx, title, body, after) => async (changes) => {
  const lines = Object.entries(changes).map(([k, v]) => t('settings.save.change_line', { key: k, from: v.from, to: v.to }));
  if (!(await ctx.guard.ask({ title: t('settings.save.title', { title, n: lines.length }), lines, cta: t('common.save') }))) return false;
  try {
    await ctx.admin.saveSettings(body(changes));
    after?.(changes);
    ctx.toast(t('common.saved'), { kind: 'ok' });
    ctx.onWrite?.();
    return true;
  } catch (e) {
    ctx.toast(t('settings.toast.not_saved', { message: messageOf(e) }), { kind: 'warn' });
    return false;
  }
};
