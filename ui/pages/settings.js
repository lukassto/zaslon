import { ui } from '../index.js';
import { PRESETS_URL, localizePresets } from '../lib/theme.js';
import { mcpSection } from './settings-mcp.js';
import { formTab } from './settings-form.js';
import { themeTab } from './settings-theme.js';
import { Loaded, messageOf } from './kit.js';
import { languageChoices, t } from '../lib/i18n.js';

/** Tab ids in order; the label is `settings.tab.<id>`, looked up when the page renders. */
export const TABS = Object.freeze(['general', 'theme', 'approvals', 'security', 'data', 'about']);
const RANGES = Object.freeze(['1', '7', '14', '30']);
const LOG_LEVELS = Object.freeze(['error', 'warn', 'info', 'debug']);

/**
 * Saves the changed fields through Enable changes and a confirmation, then reports back.
 * @param {import('../app/context.js').AppContext} ctx
 * @param {string} title
 * @param {(changes: Record<string, { from: string, to: string }>) => Record<string, unknown>} body The settings document for the changes.
 * @param {(changes: Record<string, { from: string, to: string }>) => void} [after] Runs once the save went through.
 */
const saver = (ctx, title, body, after) => async (/** @type {Record<string, { from: string, to: string }>} */ changes) => {
  const lines = Object.entries(changes).map(([k, v]) => t('settings.save.change_line', { key: k, from: v.from, to: v.to }));
  if (!(await ctx.guard.ask({ title: t('settings.save.title', { title, n: lines.length }), lines, cta: t('common.save') }))) return false;
  try {
    await ctx.admin.saveSettings(body(changes));
    after?.(changes);
    ctx.toast(t('common.saved'), { kind: 'ok' });
    ctx.onWrite?.();
    return true;
  } catch (e) {
    ctx.toast(t('settings.toast.not_saved', { message: messageOf(e) }), { kind: 'warn' });
    return false;
  }
};

/** @param {any} s the settings document @param {import('../app/context.js').AppContext} ctx */
function tabsOf(s, ctx) {
  const num = (/** @type {Record<string, any>} */ c, /** @type {string} */ k) => Number(c[k].to);
  return {
    general: () => formTab({ values: { range: String(s.default_range_days), language: s.language }, sections: [{ title: t('settings.general.display.title'), note: t('settings.general.display.note'), rows: [
      { key: 'range', label: t('settings.general.range.label'), hint: t('settings.general.range.hint'), type: 'select', options: RANGES },
      { key: 'language', label: t('settings.general.language.label'), hint: t('settings.general.language.hint'), type: 'select', options: languageChoices() },
    ] }], save: saver(ctx, t('settings.general.save_title'), (c) => ({ ...(c.range && { default_range_days: num(c, 'range') }), ...(c.language && { language: c.language.to }) }), (c) => void (c.language && ctx.setLanguage(c.language.to))) }).el,
    approvals: () => formTab({ values: {}, sections: [
      { title: t('settings.approvals.durations.title'), rows: [{ key: 'a', label: t('settings.approvals.release.label'), hint: t('settings.approvals.release.hint'), type: 'static', text: t('settings.approvals.release.value') }, { key: 'b', label: t('settings.approvals.per_day.label'), hint: t('settings.approvals.per_day.hint'), type: 'static', text: t('settings.approvals.per_day.value') }] },
      { title: t('settings.approvals.popup.title'), note: t('settings.approvals.popup.note'), rows: [{ key: 'c', label: t('settings.approvals.popup.label'), type: 'static', text: t('settings.approvals.popup.value') }] },
      { title: t('settings.approvals.probation.title'), note: t('settings.approvals.probation.note'), rows: [] },
    ], save: async () => true }).el,
    security: () => formTab({ values: { idle: String(s.idle_timeout_minutes) }, sections: [
      { title: t('settings.security.writes.title'), rows: [{ key: 'arm', label: t('settings.security.arm.label'), hint: t('settings.security.arm.hint'), type: 'static', text: t('settings.security.arm.value') }, { key: 'lock', label: t('settings.security.lock.label'), hint: t('settings.security.lock.hint'), type: 'static', text: t('settings.security.lock.value') }] },
      { title: t('settings.security.session.title'), rows: [{ key: 'idle', label: t('settings.security.idle.label'), hint: t('settings.security.idle.hint'), type: 'number' }, { key: 'token', label: t('settings.security.token.label'), hint: t('settings.security.token.hint'), type: 'static', text: t('settings.security.token.value') }] },
    ], save: saver(ctx, t('settings.security.save_title'), (c) => ({ idle_timeout_minutes: num(c, 'idle') })) }).el,
    data: () => ui.Stack({ gap: 'lg', children: [formTab({ values: { level: s.log_level }, sections: [
      { title: t('settings.data.audit.title'), note: t('settings.data.audit.note', { file: 'audit.jsonl' }), rows: [{ key: 'file', label: t('settings.data.audit.file'), type: 'static', text: s.about.audit_file }, { key: 'dir', label: t('settings.data.audit.dir'), type: 'static', text: s.about.state_dir }] },
      { title: t('settings.data.log.title'), rows: [{ key: 'level', label: t('settings.data.log.level'), hint: t('settings.data.log.hint'), type: 'select', options: LOG_LEVELS }] },
    ], save: saver(ctx, t('settings.data.save_title'), (c) => ({ log_level: c.level.to })) }).el, mcpSection(ctx)] }),
    about: () => ui.Form([
      ui.FormSection({ title: t('settings.about.versions.title'), rows: [ui.FormRow({ label: 'zaslon', control: ui.FormStatic(s.about.version) }), ui.FormRow({ label: t('settings.about.format.label'), control: ui.FormStatic(t('settings.about.format.value', { n: 1 })) })] }),
      ui.FormSection({ title: t('settings.about.update.title'), rows: [ui.FormRow({ label: t('settings.about.update.label'), hint: t('settings.about.update.hint'), control: ui.Cli({ text: 'zaslon update', onCopy: ctx.copy }) })] }),
    ]),
  };
}

/**
 * Settings: General, Theme, Approvals, Security, Data and logs, About. The tab is in the route (`?tab=`).
 * @param {import('../app/context.js').AppContext} ctx
 * @returns {import('../app/context.js').PageInstance}
 */
export function render(ctx) {
  /** @type {(() => void)[]} */
  const stops = [];
  const body = Loaded(async () => ({ s: await ctx.admin.settings(), data: localizePresets(await ctx.loadJson(PRESETS_URL)) }), ({ s, data }) => {
    const panes = /** @type {Record<string, () => Node>} */ (tabsOf(s, ctx));
    panes.theme = () => {
      const t = themeTab(ctx, { presets: data.presets, accents: data.accents, inks: data.inks, version: s.about.version });
      stops.push(t.destroy);
      return t.el;
    };
    const host = ui.Stack({ children: [] });
    const open = (/** @type {string} */ id) => host.replaceChildren(panes[id]());
    const tabs = ui.Tabs({ items: TABS.map((id) => ({ id, label: t(`settings.tab.${id}`) })), value: panes[ctx.params.tab] ? ctx.params.tab : 'general', onChange: open });
    open(tabs.value());
    return ui.Stack({ gap: 'lg', children: [ui.Stack({ dir: 'row', gap: 'sm', children: [tabs.el] }), host] });
  });
  return { el: body.el, destroy: () => stops.forEach((f) => f()) };
}
