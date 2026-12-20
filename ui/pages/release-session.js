/** Release a tainted session: the dashboard form of `zaslon taint clear --session ID`. */
import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { messageOf } from './kit.js';
import { clearCommand } from './taint-text.js';

/** The word that unlocks the confirm button. The server asks for the same word. */
export const CONFIRM_WORD = 'release';

/**
 * Asks, then releases. A release has no undo, so the dialog says what happens and asks for a typed word.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {string} id The session id as the audit shows it.
 * @param {() => Promise<void> | void} refresh Runs after the release went through.
 * @returns {Promise<boolean>} True when the session was released.
 */
export async function releaseSession(ctx, id, refresh) {
  if (!ctx.guard.quick()) return false;
  let typed = '';
  const input = ui.Input({ label: t('release.type_label', { word: CONFIRM_WORD }), placeholder: CONFIRM_WORD });
  input.addEventListener('input', () => { typed = input.value.trim(); });
  const extra = ui.Stack({ gap: 'sm', children: [
    ui.Text({ text: t('release.same_as'), tone: 'note', as: 'p' }),
    ui.Cli({ text: clearCommand(id), onCopy: ctx.copy }),
    ui.Field({ label: t('release.type_label', { word: CONFIRM_WORD }), control: input }),
  ] });
  const ok = await ctx.guard.ask({
    title: t('release.title', { id }),
    lines: [t('release.line_one'), t('release.line_two')],
    extra, ready: () => typed === CONFIRM_WORD, cta: t('release.cta'),
  });
  if (!ok) return false;
  try {
    await ctx.admin.releaseSession(id, CONFIRM_WORD);
    ctx.toast(t('release.done'), { kind: 'ok' });
    ctx.onWrite?.();
    await refresh();
    return true;
  } catch (e) {
    ctx.toast(t('release.failed', { message: messageOf(e) }), { kind: 'warn' });
    return false;
  }
}
