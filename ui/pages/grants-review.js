/** The add sheet, steps 2 and 3: what the grant will do in one sentence, and for a forever grant the folder typed again. */
import { ui } from '../index.js';
import { clock } from '../lib/clock.js';
import { t } from '../lib/i18n.js';
import { broadText, lifetimeText, listText, lowersLabels, previewLines, whenShort, whenText } from './grants-text.js';
import { hint } from './grants-fields.js';

const SECOND_MS = 1000;
/** Events that put text into a field from outside the keyboard. */
const OUTSIDE_INPUT = Object.freeze(['paste', 'drop', 'dragover', 'dragenter']);

/** @param {import('./grants-sheet.js').Pick} p @returns {string} The plain sentence that opens the review, built from the values. */
export function sentenceOf(p) {
  const globs = listText(p.globs);
  if (p.forever) return t('grants.review.sentence_forever', { globs, folder: p.under });
  return t('grants.review.sentence', { globs, folder: p.under, until: whenShort(clock().now() + p.forSeconds * SECOND_MS, clock().now()) });
}

/** @param {import('./grants-sheet.js').Pick} p @returns {HTMLElement} What the grant lowers, in plain words with the rule ids under them. */
function lowersBlock(p) {
  const rows = [['config', 'persistence.config-file-write'], ['instructions', 'selfprotect.guard-file-write']];
  return ui.Stack({ gap: 'xs', children: rows.map(([kind, rule]) => {
    const on = p.check.lowers.includes(kind);
    return ui.Stack({ gap: 'none', children: [ui.Text({ text: on ? lowersLabels([kind])[0] : t('grants.review.not_lowered', { kind: lowersLabels([kind])[0] }), tone: on ? 'default' : 'dim' }), ui.Text({ text: rule, mono: true, tone: 'dim' })] });
  }) });
}

/** @param {import('./grants-sheet.js').Pick} p @returns {Node} The summary of step 2. */
function summary(p) {
  const lifetime = p.forever ? t('grants.review.until_revoked') : t('grants.review.lifetime', { dur: lifetimeText(p.forSeconds), when: whenText(clock().now() + p.forSeconds * SECOND_MS, clock().now()) });
  const rows = /** @type {[string, import('../lib/dom.js').Child][]} */ ([
    [t('grants.review.folder'), ui.Text({ text: p.under, mono: true })],
    [t('grants.review.globs'), ui.Globchips({ globs: p.globs })],
    [t('grants.review.lifetime_label'), lifetime],
    [t('grants.review.lowers'), lowersBlock(p)],
  ]);
  const lines = previewLines({ dir: p.under, globs: p.globs, broad: p.check.broad }).map(([text, tone]) => /** @type {[string, 'win' | 'dim']} */ ([text, tone]));
  return ui.Stack({ gap: 'sm', children: [
    ui.Text({ text: sentenceOf(p), as: 'p' }),
    ui.Facts({ rows }),
    ui.Stack({ gap: 'xs', children: [ui.Text({ text: t('grants.review.preview'), tone: 'dim' }), ui.Codeblock({ variant: 'trace', lines })] }),
    p.check.broad.length ? hint(broadText(p.check.broad), 'warn') : null,
    ui.Text({ text: t('grants.review.still_judges'), tone: 'dim', as: 'p' }),
  ].filter((n) => n !== null) });
}

/**
 * Step 2: the summary. Back returns to step 1 with what was typed.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {import('./grants-sheet.js').Pick} p
 * @returns {Promise<'go' | 'back' | 'cancel'>}
 */
export async function reviewGrant(ctx, p) {
  let back = false;
  const dialog = ctx.guard.prepare({
    title: t('grants.review.title', { folder: p.under }), intro: summary(p), linesLast: true, warn: t('grants.review.loosens'), cap: p.forever ? t('grants.review.more_follows') : t('grants.review.audited'),
    cta: p.forever ? t('grants.review.continue') : t('grants.review.create'), cancelLabel: t('common.back'),
  });
  dialog.cancel.addEventListener('click', () => { back = true; });
  if (await dialog.show()) return 'go';
  return back ? 'back' : 'cancel';
}

/** @param {HTMLInputElement} input Blocks everything but the keyboard, so the folder is read and typed, never pasted. */
export function typedOnly(input) {
  for (const ev of OUTSIDE_INPUT) input.addEventListener(ev, (e) => e.preventDefault());
  input.addEventListener('beforeinput', (e) => {
    if (/^insertFrom(Paste|Drop)/.test(/** @type {InputEvent} */ (e).inputType)) e.preventDefault();
  });
}

/**
 * Step 3, for a forever grant only: the folder typed again. The button unlocks on an exact match and a check mark shows it.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {import('./grants-sheet.js').Pick} p
 * @returns {Promise<{ typed: string } | 'back' | null>} The typed folder, `back` for the Back button, or null when the person gave up.
 */
export async function confirmForever(ctx, p) {
  const input = /** @type {HTMLInputElement} */ (ui.Input({ label: t('grants.forever.type_label') }));
  typedOnly(input);
  const feedback = ui.Text({ text: '', tone: 'ok' });
  const tick = ui.Icon({ name: 'check' });
  tick.toggleAttribute('hidden', true);
  const match = () => input.value === p.under;
  input.addEventListener('input', () => {
    tick.toggleAttribute('hidden', !match());
    feedback.textContent = match() ? t('grants.forever.match') : input.value ? t('grants.forever.no_match') : '';
    feedback.dataset.tone = match() ? 'ok' : 'warn';
  });
  const label = ui.Stack({ dir: 'row', gap: 'xs', children: [ui.Text({ text: t('grants.forever.type_label') }), ui.Text({ text: p.under, mono: true })] });
  const extra = ui.Stack({ gap: 'xs', children: [ui.Field({ label, control: ui.Stack({ dir: 'row', gap: 'xs', children: [input, tick] }) }), feedback, ui.Text({ text: t('grants.forever.no_paste'), tone: 'dim', as: 'p' })] });
  const dialog = ctx.guard.prepare({
    title: t('grants.forever.title', { folder: p.under }), lines: [t('grants.forever.lead', { globs: listText(p.globs) })], warn: t('grants.forever.prefer'), extra,
    cta: t('grants.forever.cta'), cancelLabel: t('common.back'), ready: match,
  });
  let back = false;
  dialog.cancel.addEventListener('click', () => { back = true; });
  if (await dialog.show()) return { typed: input.value };
  return back ? 'back' : null;
}
