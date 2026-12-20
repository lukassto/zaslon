import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { t } from '../lib/i18n.js';
import { suggestionCard } from './learn-card-view.js';
import { lifetime, messageOf } from './kit.js';

/** How long a decision can be undone before it is sent, like the other pages that decide. */
const UNDO_MS = 10000;
/** Approve stays inactive this long after a card appears, so a reflex key press cannot approve. */
const ARM_MS = 600;

/**
 * Sends one decision. A refusal is reported and the list is reloaded by the caller, so the card comes back.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {any} s
 * @param {'approve' | 'dismiss'} kind
 */
async function sendDecision(ctx, s, kind) {
  try {
    await (kind === 'approve' ? ctx.admin.applySuggestion(s.id) : ctx.admin.dismissSuggestion(s.id, 0));
    if (kind === 'approve') ctx.onWrite?.();
  } catch (e) {
    ctx.toast(t(kind === 'approve' ? 'learn.apply_failed' : 'learn.dismiss_failed', { message: messageOf(e) }), { kind: 'warn' });
  }
}

/**
 * Sends the decisions that still wait for their undo window, for a page that is left: the person already confirmed them.
 * @param {Map<string, { timer: unknown, run: () => Promise<void> }>} pending
 */
function sendAll(pending) {
  for (const { timer, run } of pending.values()) {
    clock().clearTimeout(timer);
    void run();
  }
}

/**
 * The confirmation before an approval: what is created, that it starts on probation, and what it never covers.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {any} s
 * @returns {Promise<boolean>}
 */
function confirmApprove(ctx, s) {
  const days = lifetime(s.suggested_lifetime_seconds);
  return ctx.guard.ask({ title: t('learn.confirm.title', { sample: s.shape }), lines: [t('learn.approve', { days, shape: s.shape, project: s.project }), t('learn.confirm.probation')], never: t('learn.never'), loosens: t('learn.loosens'), cta: t('common.approve') });
}

/**
 * One suggestion at a time as a card with a pager. Approve is the only primary action; Dismiss and Later are ghost.
 * A decision leaves the list at once, can be undone for ten seconds and is sent after that.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ suggestions: any[], reload: () => void }} o
 * @returns {{ el: HTMLElement, handleKey: (key: string) => boolean, destroy: () => void }}
 */
export function suggestionsPane(ctx, { suggestions, reload }) {
  /** @type {any[]} */
  let items = [...suggestions];
  let at = 0;
  let shownAt = clock().now();
  /** @type {Map<string, { timer: unknown, run: () => Promise<void> }>} */
  const pending = new Map();
  const host = ui.Stack({ children: [] });
  const decide = (/** @type {any} */ s, /** @type {'approve' | 'dismiss'} */ kind) => {
    const send = async () => {
      pending.delete(s.id);
      await sendDecision(ctx, s, kind);
      reload();
    };
    const index = items.indexOf(s);
    items = items.filter((x) => x !== s);
    at = Math.min(at, Math.max(0, items.length - 1));
    const timer = clock().setTimeout(send, UNDO_MS);
    pending.set(s.id, { timer, run: send });
    paint();
    const undo = () => {
      clock().clearTimeout(timer);
      pending.delete(s.id);
      items.splice(index, 0, s);
      at = index;
      paint();
      ctx.toast(t('learn.toast.undone'), { kind: 'ok' });
    };
    ctx.toast(t(kind === 'approve' ? 'learn.toast.approved' : 'learn.toast.dismissed', { shape: s.shape }), { kind: 'info', life: UNDO_MS, undo });
  };
  const approve = async (/** @type {any} */ s) => {
    if ((await confirmApprove(ctx, s)) && items.includes(s)) decide(s, 'approve');
  };
  const later = (/** @type {any} */ s) => {
    items = [...items.filter((x) => x !== s), s];
    at = Math.min(at, items.length - 1);
    paint();
    ctx.toast(t('learn.toast.later'), { kind: 'info' });
  };
  const step = (/** @type {number} */ by) => { at = (at + by + items.length) % items.length; paint(); };

  function paint() {
    shownAt = clock().now();
    const s = items[at];
    host.replaceChildren(s ? suggestionCard(ctx, s, { at, total: items.length, step, later, approve, dismiss: (x) => decide(x, 'dismiss') }) : ui.Empty({ text: t('learn.empty'), action: ui.Cli({ text: 'zaslon learn', onCopy: ctx.copy }) }));
  }
  paint();

  return {
    el: host,
    /** `a` and `d` decide the open card; `a` still needs the confirmation, so it never sends by itself. */
    handleKey(key) {
      const s = items[at];
      const k = key.toLowerCase();
      if (!s || !['a', 'd'].includes(k)) return false;
      if (k === 'd') decide(s, 'dismiss');
      else if (clock().now() - shownAt < ARM_MS) ctx.toast(t('needstack.too_soon'), { kind: 'info' });
      else void approve(s);
      return true;
    },
    destroy: () => sendAll(pending),
  };
}
