import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { messageOf, note } from './kit.js';

const HOUR_S = 3600;
const DURATIONS = Object.freeze([1, 4, 8, 24]);

/**
 * The form of the New release dialog.
 * @returns {{ el: HTMLElement, read: () => { dir?: string, session?: string, hours: number, subagents: boolean }, error: () => string | null }}
 */
function releaseForm() {
  let kind = 'dir';
  let hours = DURATIONS[0];
  let subagents = false;
  const dir = ui.Input({ label: t('approvals.release.directory'), value: '~/work/', kind: 'text' });
  const session = ui.Input({ label: t('approvals.release.session_id'), placeholder: t('approvals.release.session_placeholder') });
  const target = ui.Stack({ children: [ui.Field({ label: t('approvals.release.directory'), control: dir })], gap: 'sm' });
  const scope = ui.Segmented({ value: kind, items: [{ value: 'dir', label: t('approvals.release.directory') }, { value: 'session', label: t('approvals.release.this_session') }], onChange(v) {
    kind = v;
    target.replaceChildren(kind === 'dir' ? ui.Field({ label: t('approvals.release.directory'), control: dir }) : ui.Field({ label: t('approvals.release.session_id'), control: session }));
  } });
  const length = ui.Segmented({ value: String(hours), items: DURATIONS.map((h) => ({ value: String(h), label: t('approvals.span.hours', { n: h }) })), onChange: (v) => { hours = Number(v); } });
  const el = ui.Stack({ gap: 'sm', children: [ui.Field({ label: t('approvals.release.scope'), control: scope.el }), target, ui.Field({ label: t('approvals.release.duration'), control: length.el }), ui.Check({ label: t('approvals.release.subagents'), onChange: (v) => { subagents = v; } }), note(t('approvals.release.never_lowered', { list: t('approvals.release.never') }))] });
  return {
    el,
    read: () => (kind === 'dir' ? { dir: dir.value.trim(), hours, subagents } : { session: session.value.trim(), hours, subagents }),
    error: () => ((kind === 'dir' ? dir.value.trim().length < 2 : !session.value.trim()) ? t('approvals.release.enter_target') : null),
  };
}

/**
 * New release: the form, then the confirmation that proves presence, then the write.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {() => Promise<void>} refresh
 */
export async function newRelease(ctx, refresh) {
  if (!ctx.guard.quick()) return;
  const form = releaseForm();
  const first = ui.Dialog({ title: t('approvals.release.dialog_title'), lines: [t('approvals.release.dialog_line')], extra: form.el, validate: form.error, cta: t('approvals.release.review') });
  if (!(await first.show())) return;
  const v = form.read();
  const target = v.dir ? t('approvals.release.target_dir', { dir: v.dir }) : t('approvals.release.target_session', { session: v.session });
  const ok = await ctx.guard.ask({ title: t('approvals.release.confirm_title', { target, hours: v.hours }), lines: [t('approvals.release.confirm_line', { hours: v.hours }), t('approvals.release.confirm_subagents', { included: v.subagents ? 'yes' : 'no' })], never: t('approvals.release.never'), loosens: t('approvals.release.loosens'), cta: t('approvals.release.create') });
  if (!ok) return;
  try {
    await ctx.admin.createRelease({ dir: v.dir, session: v.session, for_seconds: v.hours * HOUR_S, subagents: v.subagents });
    ctx.toast(t('approvals.release.created'), { kind: 'ok' });
    ctx.onWrite?.();
    await refresh();
  } catch (e) {
    ctx.toast(t('approvals.release.failed', { message: messageOf(e) }), { kind: 'warn' });
  }
}
