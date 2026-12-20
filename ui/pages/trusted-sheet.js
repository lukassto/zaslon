/** The add sheet of the trusted hosts tab: a pattern with a live check, then a summary and the host typed again. */
import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { t } from '../lib/i18n.js';
import { messageOf } from './kit.js';
import { matchesOf, previewOf, typeLabel } from './trusted-text.js';

const CHECK_DELAY_MS = 180;
const NOTE_MAX = 80;

/**
 * Step 1: the pattern and an optional note, checked by the server while the person types.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ pattern: string, note: string }} start
 * @returns {Promise<{ pattern: string, note: string, check: any } | null>} Null when the person cancelled.
 */
async function pickPattern(ctx, start) {
  /** @type {any} */
  let current = null;
  let serial = 0;
  /** @type {unknown} */
  let timer = null;
  const preview = ui.Stack({ gap: 'xs', children: [] });
  const pattern = ui.Input({ label: t('trusted.sheet.pattern'), value: start.pattern, placeholder: t('trusted.sheet.placeholder') });
  const note = ui.Input({ label: t('trusted.sheet.note'), value: start.note, placeholder: t('trusted.sheet.note_placeholder'), maxLength: NOTE_MAX });
  const hint = () => preview.replaceChildren(ui.Text({ text: t('trusted.sheet.accepted'), tone: 'note', as: 'p' }));
  const ready = () => Boolean(current) && current.issue !== 'refused' && current.issue !== 'duplicate';

  /** @param {any} c */
  function show(c) {
    const p = previewOf(c);
    preview.replaceChildren(ui.Notice({ tone: p.tone === 'bad' ? 'bad' : p.tone === 'warn' ? 'warn' : 'info', title: p.type || undefined, body: p.text }));
  }
  /** Asks the server about the field; an older answer never replaces a newer one. */
  async function check() {
    const mine = ++serial;
    const value = pattern.value.trim();
    if (!value) { current = null; hint(); dialog.refresh(); return; }
    try {
      const c = await ctx.admin.checkTrustedHost(value);
      if (mine !== serial) return;
      current = c;
      show(c);
    } catch (e) {
      if (mine !== serial) return;
      current = null;
      preview.replaceChildren(ui.Notice({ tone: 'bad', body: messageOf(e) }));
    }
    dialog.refresh();
  }
  pattern.addEventListener('input', () => {
    current = null;
    clock().clearTimeout(timer);
    timer = clock().setTimeout(() => void check(), CHECK_DELAY_MS);
  });
  const extra = ui.Stack({ gap: 'sm', children: [ui.Field({ label: t('trusted.sheet.pattern'), control: pattern }), ui.Field({ label: t('trusted.sheet.note'), control: note }), preview] });
  const dialog = ui.Dialog({
    title: t('trusted.sheet.title'), lines: [t('trusted.sheet.lead')], extra, cta: t('trusted.sheet.review'),
    ready,
    // The answer must be the one for what is in the field now, so a fast Return cannot pass an old check.
    validate: async () => { await check(); return ready() ? null : t('trusted.sheet.fix'); },
  });
  hint();
  if (start.pattern) void check();
  const ok = await dialog.show();
  clock().clearTimeout(timer);
  return ok && current ? { pattern: current.canonical, note: note.value.trim(), check: current } : null;
}

/**
 * Step 2: the summary, and the host typed again. The presence line and the grace notice come from the guard.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ pattern: string, note: string, check: any }} pick
 * @returns {Promise<'trust' | 'back' | 'cancel'>}
 */
async function confirmHost(ctx, { pattern, note, check }) {
  let typed = '';
  let back = false;
  const feedback = ui.Text({ text: '', tone: 'ok' });
  const input = ui.Input({ label: t('trusted.confirm.type_label'), kind: 'text' });
  input.addEventListener('input', () => {
    typed = input.value;
    feedback.textContent = typed === pattern ? t('trusted.confirm.match') : '';
  });
  const rows = /** @type {[string, import('../lib/dom.js').Child][]} */ ([
    [t('trusted.confirm.pattern'), ui.Text({ text: pattern, mono: true })],
    [t('trusted.confirm.type'), typeLabel(check)],
    [t('trusted.confirm.scope'), matchesOf(check)],
    ...(note ? [[t('trusted.confirm.note'), note]] : []),
  ]);
  // The answer is never shown in the field or under it: the person has to read the pattern and type it.
  const label = ui.Stack({ dir: 'row', gap: 'xs', children: [ui.Text({ text: t('trusted.confirm.type_label') }), ui.Text({ text: pattern, mono: true })] });
  const intro = ui.Stack({ gap: 'sm', children: [ui.Facts({ rows }), ui.Text({ text: t('trusted.confirm.egress'), as: 'p' })] });
  const extra = ui.Stack({ gap: 'xs', children: [ui.Field({ label, control: input }), feedback] });
  const dialog = ctx.guard.prepare({ title: t('trusted.confirm.title', { pattern }), intro, warn: t('trusted.confirm.loosens'), extra, cap: t('trusted.confirm.audited'), cta: t('trusted.confirm.cta'), cancelLabel: t('common.back'), ready: () => typed === pattern });
  // Back is the cancel button of this step; Escape and leaving the page still cancel the whole sheet.
  dialog.cancel.addEventListener('click', () => { back = true; });
  if (await dialog.show()) return 'trust';
  return back ? 'back' : 'cancel';
}

/**
 * The two steps until the person trusts the host or gives up. Back from step 2 returns to step 1 with what was typed.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ pattern: string, note: string }} start
 * @returns {Promise<{ pattern: string, note: string } | null>}
 */
async function choose(ctx, start) {
  const pick = await pickPattern(ctx, start);
  if (!pick) return null;
  const answer = await confirmHost(ctx, pick);
  if (answer === 'back') return choose(ctx, { pattern: pick.pattern, note: pick.note });
  return answer === 'trust' ? pick : null;
}

/**
 * Add a trusted host: the two steps, then the write. Reports the pattern that was added.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {{ pattern?: string, note?: string }} [start] A pattern to begin with, from an example chip.
 * @returns {Promise<{ pattern: string } | null>}
 */
export async function addTrustedHost(ctx, { pattern = '', note = '' } = {}) {
  if (!ctx.guard.quick()) return null;
  const pick = await choose(ctx, { pattern, note });
  if (!pick) return null;
  try {
    const res = await ctx.admin.addTrustedHost({ pattern: pick.pattern, note: pick.note, confirm: pick.pattern });
    ctx.onWrite?.();
    return { pattern: res.host.pattern };
  } catch (e) {
    ctx.toast(t('trusted.toast.failed', { message: messageOf(e) }), { kind: 'warn' });
    return null;
  }
}
