import { messageOf } from './kit.js';

const REPLAY_DAYS = 14;

/**
 * Saves the draft policy: replay for the confirmation text, the confirmation with presence, then the write.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {ReturnType<typeof import('./rules-state.js').createDraft>} draft
 * @param {string} baseHash Hash of the file the draft started from; the server refuses the save when the file moved on.
 * @returns {Promise<string | null>} The new hash, or null when nothing was written.
 */
export async function saveDraft(ctx, draft, baseHash) {
  if (!ctx.guard.quick()) return null;
  if (!draft.valid()) {
    ctx.toast('Fix the errors first. Nothing was written.', { kind: 'warn' });
    return null;
  }
  let rep;
  try {
    rep = await ctx.admin.replayDiff({ text: draft.text(), since_days: REPLAY_DAYS });
  } catch (e) {
    ctx.toast(messageOf(e), { kind: 'warn' });
    return null;
  }
  const looser = rep.draft.allow > rep.current.allow;
  const ok = await ctx.guard.ask({
    title: 'Save the user policy',
    lines: ['New or changed rules start on probation: watched for 7 days or 20 calls.', 'Backup first (never deleted), atomic write, then trust re-pin and an audit entry.', `Replay, ${REPLAY_DAYS} days: ${rep.changed} past calls change verdict.`],
    loosens: looser ? `${rep.draft.allow - rep.current.allow} past calls would run without a prompt.` : undefined, cta: 'Save and re-pin'
  });
  if (!ok) return null;
  try {
    const saved = await ctx.admin.savePolicy({ text: draft.text(), base_hash: baseHash });
    ctx.toast(`Saved. Previous version kept as ${saved.backup}`, { kind: 'ok' });
    ctx.onWrite?.();
    return saved.hash;
  } catch (e) {
    ctx.toast(`Not saved: ${messageOf(e)}`, { kind: 'warn' });
    return null;
  }
}
