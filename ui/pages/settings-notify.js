/** Settings, Notifications: the channels of `zaslon notify`, which events go where, quiet hours and limits. Credentials are references only. */
import { ui } from '../index.js';
import { createAutosave } from '../lib/autosave.js';
import { t } from '../lib/i18n.js';
import { messageOf, note } from './kit.js';
import { addSection, channelSections, limitsSection, quietSection, routingSection } from './settings-notify-sections.js';
import { changes, clone, problemOf, shown } from './settings-notify-model.js';

/**
 * Saves the draft after the confirmation, which lists every changed key by its path and shows no value of a secret (there is none).
 * @param {import('./settings-notify-sections.js').NotifyState} st
 */
async function save(st) {
  const { ctx } = st;
  const bad = problemOf(st.draft, st.data.types);
  // A half-typed channel is not an error to shout about: the line under the title says what is missing, and the save
  // goes through once the draft is valid.
  st.pending.textContent = bad ? t('settings.notify.waiting', { message: bad }) : '';
  if (bad) return;
  const lines = Object.entries(changes(st.base, st.draft)).map(([k, v]) => t('settings.save.change_line', { key: k, from: shown(k, v.from), to: shown(k, v.to) }));
  if (!lines.length) return;
  if (!(await ctx.guard.ask({ title: t('settings.save.title', { title: t('settings.notify.save_title'), n: lines.length }), lines, cta: t('common.save') }))) {
    // Declined: show what is stored, not what was typed.
    st.draft = clone(st.base);
    st.build();
    return;
  }
  try {
    st.data = await ctx.admin.saveNotify({ ...st.draft, base_hash: st.data.hash });
    st.base = clone(st.data);
    st.draft = clone(st.data);
    ctx.toast(t('common.saved'), { kind: 'ok' });
    ctx.onWrite?.();
    st.build();
  } catch (e) {
    ctx.toast(t('settings.toast.not_saved', { message: messageOf(e) }), { kind: 'warn' });
  }
}

/**
 * Sends the test message, or the digest of this moment, through a saved channel after asking, and shows what came of it.
 * @param {import('./settings-notify-sections.js').NotifyState} st @param {string} name @param {boolean} [digest]
 */
async function sendTest(st, name, digest = false) {
  const { ctx } = st;
  const words = digest
    ? { title: t('settings.notify.digest.send_title', { name }), lines: [t('settings.notify.digest.line_sends'), t('settings.notify.digest.line_content')], cta: t('settings.notify.digest.send') }
    : { title: t('settings.notify.test.title', { name }), lines: [t('settings.notify.test.line_sends'), t('settings.notify.test.line_content')], cta: t('settings.notify.test.send') };
  if (!(await ctx.guard.ask(words))) return;
  try {
    const r = await ctx.admin.testNotify(name, digest);
    const reason = t(`settings.notify.reason.${r.message || 'transient'}`);
    const done = digest ? t('settings.notify.digest.ok', { name }) : t('settings.notify.test.ok', { name });
    const failed = digest ? t('settings.notify.digest.failed', { name, reason }) : t('settings.notify.test.failed', { name, reason });
    ctx.toast(r.ok ? done : failed, { kind: r.ok ? 'ok' : 'warn' });
    st.data.state = (await ctx.admin.notify()).state;
    st.build();
  } catch (e) {
    ctx.toast(t('settings.notify.test.not_sent', { message: messageOf(e) }), { kind: 'warn' });
  }
}

/** @param {import('./settings-notify-sections.js').NotifyState} st @returns {Node[]} */
function introOf(st) {
  return [note(t('settings.notify.intro')), ...(st.data.present ? [] : [ui.Notice({ tone: 'info', body: t('settings.notify.absent', { file: 'notify.yml' }) })])];
}

/**
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {{ el: HTMLElement, destroy: () => void }}
 */
export function notifyTab(ctx) {
  const host = ui.Stack({ gap: 'lg', children: [ui.Skeleton({ rows: 3 })] });
  const auto = createAutosave(() => save(st));
  const pending = note('');
  /** @type {import('./settings-notify-sections.js').NotifyState} */
  const st = {
    ctx, pending, data: null, base: null, draft: null, refreshers: [], open: new Set(), build: () => build(), sendTest: (name, digest) => sendTest(st, name, digest),
    touch: () => {
      auto.schedule();
      st.refreshers.forEach((f) => f());
    },
  };
  function build() {
    st.refreshers = [];
    if (st.data.problem) {
      host.replaceChildren(...introOf(st), ui.Notice({ tone: 'bad', title: t('settings.notify.problem.title', { file: 'notify.yml' }), body: st.data.problem }), note(t('settings.notify.problem.fix', { file: st.data.path })));
      return;
    }
    host.replaceChildren(ui.Form([
      ...introOf(st), pending,
      ui.Heading({ text: t('settings.notify.channels.title'), variant: 'section', hint: t('settings.notify.channels.hint') }), ...channelSections(st), addSection(st),
      ui.Heading({ text: t('settings.notify.rules.title'), variant: 'section', hint: t('settings.notify.rules.hint') }), routingSection(st), quietSection(st), limitsSection(st),
    ]));
  }
  ctx.admin.notify().then((d) => {
    st.data = d;
    st.base = clone(d);
    st.draft = clone(d);
    build();
  }, (e) => host.replaceChildren(ui.Notice({ tone: 'bad', title: t('common.could_not_load'), body: messageOf(e) })));
  return { el: host, destroy: () => void auto.flush() };
}
