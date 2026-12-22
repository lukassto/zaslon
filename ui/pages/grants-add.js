/** Add a grant: the steps until the person gives up or the grant is written. */
import { t } from '../lib/i18n.js';
import { messageOf } from './kit.js';
import { confirmForever, reviewGrant } from './grants-review.js';
import { pickGrant } from './grants-sheet.js';

/**
 * Step 1, then the review, then for a forever grant the typed folder. Back goes one step back and keeps what was typed.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {Parameters<typeof pickGrant>[1]} start
 * @returns {Promise<{ typed: string, pick: import('./grants-sheet.js').Pick } | { typed: '', pick: import('./grants-sheet.js').Pick } | null>}
 */
async function choose(ctx, start) {
  const pick = await pickGrant(ctx, start);
  if (!pick) return null;
  const again = () => choose(ctx, { ...start, state: pick.state, fresh: true });
  const answer = await reviewGrant(ctx, pick);
  if (answer === 'back') return again();
  if (answer === 'cancel') return null;
  if (!pick.forever) return { typed: '', pick };
  const forever = await confirmForever(ctx, pick);
  if (forever === 'back') return again();
  return forever ? { typed: forever.typed, pick } : null;
}

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @param {Parameters<typeof pickGrant>[1]} start
 * @returns {Promise<any | null>} The grant the server made, or null.
 */
export async function addGrant(ctx, start) {
  if (!ctx.guard.quick()) return null;
  const done = await choose(ctx, start);
  if (!done) return null;
  const { pick, typed } = done;
  try {
    const res = await ctx.admin.addGrant({ under: pick.under, globs: pick.globs, for_seconds: pick.forSeconds, forever: pick.forever, confirm_forever: pick.forever, confirm: typed });
    ctx.onWrite?.();
    return res.grant;
  } catch (e) {
    ctx.toast(t('grants.toast.failed', { message: messageOf(e) }), { kind: 'warn' });
    return null;
  }
}
