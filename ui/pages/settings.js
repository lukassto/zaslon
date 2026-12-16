import { ui } from '../index.js';
import { PRESETS_URL } from '../lib/theme.js';
import { mcpSection } from './settings-mcp.js';
import { formTab } from './settings-form.js';
import { themeTab } from './settings-theme.js';
import { Loaded, messageOf } from './kit.js';
import { languageChoices } from '../lib/i18n.js';

export const TABS = Object.freeze([['general', 'General'], ['theme', 'Theme'], ['approvals', 'Approvals'], ['security', 'Security'], ['data', 'Data and logs'], ['about', 'About']]);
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
  const lines = Object.entries(changes).map(([k, v]) => `${k}: ${v.from} to ${v.to}`);
  if (!(await ctx.guard.ask({ title: `${title} (${lines.length} change${lines.length === 1 ? '' : 's'})`, lines, cta: 'Save' }))) return false;
  try {
    await ctx.admin.saveSettings(body(changes));
    after?.(changes);
    ctx.toast('Saved', { kind: 'ok' });
    ctx.onWrite?.();
    return true;
  } catch (e) {
    ctx.toast(`Not saved: ${messageOf(e)}`, { kind: 'warn' });
    return false;
  }
};

/** @param {any} s the settings document @param {import('../app/context.js').AppContext} ctx */
function tabsOf(s, ctx) {
  const num = (/** @type {Record<string, any>} */ c, /** @type {string} */ k) => Number(c[k].to);
  return {
    general: () => formTab({ values: { range: String(s.default_range_days), language: s.language }, sections: [{ title: 'Display', note: 'Look, mode and motion are under Theme. These defaults apply when a page opens.', rows: [
      { key: 'range', label: 'Default time range (days)', hint: 'Used by Activity and the Overview.', type: 'select', options: RANGES },
      { key: 'language', label: 'Language', hint: 'Sets the language of dates and times.', type: 'select', options: languageChoices() },
    ] }], save: saver(ctx, 'Save general settings', (c) => ({ ...(c.range && { default_range_days: num(c, 'range') }), ...(c.language && { language: c.language.to }) }), (c) => void (c.language && ctx.setLanguage(c.language.to))) }).el,
    approvals: () => formTab({ values: {}, sections: [
      { title: 'Durations', rows: [{ key: 'a', label: 'Scoped release', hint: 'Max 24 h, never extendable.', type: 'static', text: '1 h to 24 h' }, { key: 'b', label: 'UI approvals per day', hint: 'Caps approvals and releases created in this dashboard.', type: 'static', text: 'set in the config file' }] },
      { title: 'Native popup', note: 'Live asks are answered in the popup, not in this dashboard. This page only handles decisions that can wait.', rows: [{ key: 'c', label: 'Live asks', type: 'static', text: 'answered in zaslon-popup' }] },
      { title: 'Probation', note: 'A new approval is watched before it counts as trusted: 7 days or 20 calls, a surprise comes back as a card.', rows: [] },
    ], save: async () => true }).el,
    security: () => formTab({ values: { idle: String(s.idle_timeout_minutes) }, sections: [
      { title: 'Writes', rows: [{ key: 'arm', label: 'Enable changes', hint: 'Every write still asks in a dialog.', type: 'static', text: 'off until you switch it on' }, { key: 'lock', label: 'Confirm button lock', hint: 'Fixed by the guard.', type: 'static', text: '1.5 s' }] },
      { title: 'Session', rows: [{ key: 'idle', label: 'Idle timeout (minutes)', hint: 'The server stops itself.', type: 'number' }, { key: 'token', label: 'Session token', hint: 'One-time start URL, cookie is HttpOnly, SameSite=Strict.', type: 'static', text: 'valid for this tab, not stored on disk' }] },
    ], save: saver(ctx, 'Save security settings', (c) => ({ idle_timeout_minutes: num(c, 'idle') })) }).el,
    data: () => ui.Stack({ gap: 'lg', children: [formTab({ values: { level: s.log_level }, sections: [
      { title: 'Audit', note: 'audit.jsonl is the single source of truth and is never edited here.', rows: [{ key: 'file', label: 'File', type: 'static', text: s.about.audit_file }, { key: 'dir', label: 'State directory', type: 'static', text: s.about.state_dir }] },
      { title: 'Diagnostic log', rows: [{ key: 'level', label: 'Level', hint: 'Never contains command text. Local only.', type: 'select', options: LOG_LEVELS }] },
    ], save: saver(ctx, 'Save log level', (c) => ({ log_level: c.level.to })) }).el, mcpSection(ctx)] }),
    about: () => ui.Form([
      ui.FormSection({ title: 'Versions', rows: [ui.FormRow({ label: 'zaslon', control: ui.FormStatic(s.about.version) }), ui.FormRow({ label: 'Settings format', control: ui.FormStatic('version 1') })] }),
      ui.FormSection({ title: 'Update', rows: [ui.FormRow({ label: 'Check for a newer release', hint: 'Updating stays a manual command.', control: ui.Cli({ text: 'zaslon update', onCopy: ctx.copy }) })] }),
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
  const body = Loaded(async () => ({ s: await ctx.admin.settings(), data: await ctx.loadJson(PRESETS_URL) }), ({ s, data }) => {
    const panes = /** @type {Record<string, () => Node>} */ (tabsOf(s, ctx));
    panes.theme = () => {
      const t = themeTab(ctx, { presets: data.presets, accents: data.accents, inks: data.inks, version: s.about.version });
      stops.push(t.destroy);
      return t.el;
    };
    const host = ui.Stack({ children: [] });
    const open = (/** @type {string} */ id) => host.replaceChildren(panes[id]());
    const tabs = ui.Tabs({ items: TABS.map(([id, label]) => ({ id, label })), value: panes[ctx.params.tab] ? ctx.params.tab : 'general', onChange: open });
    open(tabs.value());
    return ui.Stack({ gap: 'lg', children: [ui.Stack({ dir: 'row', gap: 'sm', children: [tabs.el] }), host] });
  });
  return { el: body.el, destroy: () => stops.forEach((f) => f()) };
}
