import { t } from '../lib/i18n.js';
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
    ctx.toast(t('rules.save.fix_first'), { kind: 'warn' });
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
    title: t('rules.save.title'),
    lines: [t('rules.save.probation'), t('rules.save.steps'), t('rules.save.replay', { days: REPLAY_DAYS, changed: rep.changed })],
    loosens: looser ? t('rules.save.loosens', { n: rep.draft.allow - rep.current.allow }) : undefined, cta: t('rules.save.cta')
  });
  if (!ok) return null;
  try {
    const saved = await ctx.admin.savePolicy({ text: draft.text(), base_hash: baseHash });
    ctx.toast(t('rules.save.saved', { backup: saved.backup }), { kind: 'ok' });
    ctx.onWrite?.();
    return saved.hash;
  } catch (e) {
    ctx.toast(t('rules.save.failed', { message: messageOf(e) }), { kind: 'warn' });
    return null;
  }
}
