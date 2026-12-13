import { ui } from '../index.js';
import { messageOf, note } from './kit.js';

const HOUR_S = 3600;
const DURATIONS = Object.freeze([1, 4, 8, 24]);
const NEVER = 'deny verdicts, guard files, settings and hooks, private keys and cloud credentials, tainted sessions, subagents (unless included).';

/**
 * The form of the New release dialog.
 * @returns {{ el: HTMLElement, read: () => { dir?: string, session?: string, hours: number, subagents: boolean }, error: () => string | null }}
 */
function releaseForm() {
  let kind = 'dir';
  let hours = DURATIONS[0];
  let subagents = false;
  const dir = ui.Input({ label: 'Directory', value: '~/work/', kind: 'text' });
  const session = ui.Input({ label: 'Session id', placeholder: 's-7f3a2c' });
  const target = ui.Stack({ children: [ui.Field({ label: 'Directory', control: dir })], gap: 'sm' });
  const scope = ui.Segmented({ value: kind, items: [{ value: 'dir', label: 'Directory' }, { value: 'session', label: 'This session' }], onChange(v) {
    kind = v;
    target.replaceChildren(kind === 'dir' ? ui.Field({ label: 'Directory', control: dir }) : ui.Field({ label: 'Session id', control: session }));
  } });
  const length = ui.Segmented({ value: String(hours), items: DURATIONS.map((h) => ({ value: String(h), label: `${h} h` })), onChange: (v) => { hours = Number(v); } });
  const el = ui.Stack({ gap: 'sm', children: [ui.Field({ label: 'Scope', control: scope.el }), target, ui.Field({ label: 'Duration (max 24 h, never extended)', control: length.el }), ui.Check({ label: 'Include subagents (off by default)', onChange: (v) => { subagents = v; } }), note(`Never lowered: ${NEVER}`)] });
  return {
    el,
    read: () => (kind === 'dir' ? { dir: dir.value.trim(), hours, subagents } : { session: session.value.trim(), hours, subagents }),
    error: () => ((kind === 'dir' ? dir.value.trim().length < 2 : !session.value.trim()) ? 'Enter a directory or a session id.' : null),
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
  const first = ui.Dialog({ title: 'New scoped release', lines: ['Lowers asks in this scope for a fixed time. It cannot be extended: create a new one later if needed.'], extra: form.el, validate: form.error, cta: 'Review and create' });
  if (!(await first.show())) return;
  const v = form.read();
  const target = v.dir ? `directory ${v.dir}` : `session ${v.session}`;
  const ok = await ctx.guard.ask({ title: `Create release: ${target} for ${v.hours} h`, lines: [`Lowers asks in this scope for ${v.hours} h. Not extendable.`, `Subagents ${v.subagents ? 'included' : 'not included'}.`], never: NEVER, loosens: 'every ask in the scope runs without a prompt until it expires.', cta: 'Create release' });
  if (!ok) return;
  try {
    await ctx.admin.createRelease({ dir: v.dir, session: v.session, for_seconds: v.hours * HOUR_S, subagents: v.subagents });
    ctx.toast('Release created (confirmed in the UI)', { kind: 'ok' });
    ctx.onWrite?.();
    await refresh();
  } catch (e) {
    ctx.toast(`Could not create the release: ${messageOf(e)}`, { kind: 'warn' });
  }
}
