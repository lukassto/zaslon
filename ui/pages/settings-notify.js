/** Settings, Notifications: the channels of `zaslon notify`, which events go where, quiet hours and limits. Credentials are references only. */
import { ui } from '../index.js';
import { t } from '../lib/i18n.js';
import { messageOf, note } from './kit.js';
import { addSection, channelSection, limitsSection, quietSection, routingSection } from './settings-notify-sections.js';
import { changes, clone, problemOf } from './settings-notify-model.js';

/**
 * Saves the draft after the confirmation, which lists every changed key by its path and shows no value of a secret (there is none).
 * @param {import('./settings-notify-sections.js').NotifyState} st
 */
async function save(st) {
  const { ctx } = st;
  const bad = problemOf(st.draft, st.data.types);
  if (bad) return ctx.toast(bad, { kind: 'warn' });
  const lines = Object.entries(changes(st.base, st.draft)).map(([k, v]) => t('settings.save.change_line', { key: k, from: v.from, to: v.to }));
  if (!(await ctx.guard.ask({ title: t('settings.save.title', { title: t('settings.notify.save_title'), n: lines.length }), lines, cta: t('common.save') }))) return;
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
 * Sends the test message through a saved channel, after asking, and shows what came of it.
 * @param {import('./settings-notify-sections.js').NotifyState} st @param {string} name
 */
async function sendTest(st, name) {
  const { ctx } = st;
  if (!(await ctx.guard.ask({ title: t('settings.notify.test.title', { name }), lines: [t('settings.notify.test.line_sends'), t('settings.notify.test.line_content')], cta: t('settings.notify.test.send') }))) return;
  try {
    const r = await ctx.admin.testNotify(name);
    ctx.toast(r.ok ? t('settings.notify.test.ok', { name }) : t('settings.notify.test.failed', { name, reason: t(`settings.notify.reason.${r.message || 'transient'}`) }), { kind: r.ok ? 'ok' : 'warn' });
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
 * @returns {HTMLElement}
 */
export function notifyTab(ctx) {
  const host = ui.Stack({ gap: 'lg', children: [ui.Skeleton({ rows: 3 })] });
  const bar = ui.Savebar({ onSave: () => void save(st), onDiscard: () => { st.draft = clone(st.base); build(); } });
  /** @type {import('./settings-notify-sections.js').NotifyState} */
  const st = {
    ctx, data: null, base: null, draft: null, refreshers: [], build: () => build(), sendTest: (name) => sendTest(st, name),
    touch: () => {
      bar.setCount(Object.keys(changes(st.base, st.draft)).length);
      st.refreshers.forEach((f) => f());
    },
  };
  function build() {
    st.refreshers = [];
    if (st.data.problem) {
      host.replaceChildren(...introOf(st), ui.Notice({ tone: 'bad', title: t('settings.notify.problem.title', { file: 'notify.yml' }), body: st.data.problem }), note(t('settings.notify.problem.fix', { file: st.data.path })));
      return;
    }
    host.replaceChildren(ui.Form([...introOf(st), ...st.draft.channels.map((/** @type {any} */ c) => channelSection(st, c)), addSection(st), routingSection(st), quietSection(st), limitsSection(st)]), bar.el);
    bar.setCount(Object.keys(changes(st.base, st.draft)).length);
  }
  ctx.admin.notify().then((d) => {
    st.data = d;
    st.base = clone(d);
    st.draft = clone(d);
    build();
  }, (e) => host.replaceChildren(ui.Notice({ tone: 'bad', title: t('common.could_not_load'), body: messageOf(e) })));
  return host;
}
