/** The form panes of Settings: Appearance (display defaults), Approvals and security, Data and logs. Each form saves by itself. */
import { ui } from '../index.js';
import { languageChoices, t } from '../lib/i18n.js';
import { formTab } from './settings-form.js';
import { mcpSection } from './settings-mcp.js';
import { saver } from './settings-saver.js';

const RANGES = Object.freeze(['1', '7', '14', '30']);
const LOG_LEVELS = Object.freeze(['error', 'warn', 'info', 'debug']);

/** @param {Record<string, { from: string, to: string }>} c @param {string} k */
const num = (c, k) => Number(c[k].to);

/**
 * Display defaults. The look itself (preset, mode, branding) is the theme part of the same page.
 * @param {import('../app/context.js').AppContext} ctx @param {any} s The settings document.
 */
export function displayForm(ctx, s) {
  return formTab({ values: { range: String(s.default_range_days), language: s.language }, sections: [{ title: t('settings.general.display.title'), rows: [
    { key: 'range', label: t('settings.general.range.label'), hint: t('settings.general.range.hint'), type: 'select', options: RANGES },
    { key: 'language', label: t('settings.general.language.label'), hint: t('settings.general.language.hint'), type: 'select', options: languageChoices() },
  ] }], save: saver(ctx, t('settings.general.save_title'), (c) => ({ ...(c.range && { default_range_days: num(c, 'range') }), ...(c.language && { language: c.language.to }) }), (c) => void (c.language && ctx.setLanguage(c.language.to))) });
}

/**
 * Approvals and security: what the guard fixes (shown, not editable) and the idle stop, the one value that is a setting.
 * @param {import('../app/context.js').AppContext} ctx @param {any} s
 */
export function securityForm(ctx, s) {
  /** @param {string} key @param {string} label @param {string} hint @param {string} text */
  const fixed = (key, label, hint, text) => ({ key, label, hint, type: /** @type {const} */ ('static'), text });
  return formTab({ values: { idle: String(s.idle_timeout_minutes) }, sections: [
    { title: t('settings.approvals.durations.title'), rows: [fixed('release', t('settings.approvals.release.label'), t('settings.approvals.release.hint'), t('settings.approvals.release.value')), fixed('per_day', t('settings.approvals.per_day.label'), t('settings.approvals.per_day.hint'), t('settings.approvals.per_day.value'))] },
    { title: t('settings.approvals.popup.title'), note: t('settings.approvals.popup.note'), rows: [{ key: 'popup', label: t('settings.approvals.popup.label'), type: 'static', text: t('settings.approvals.popup.value') }] },
    { title: t('settings.approvals.probation.title'), note: t('settings.approvals.probation.note'), rows: [] },
    { title: t('settings.security.writes.title'), rows: [fixed('arm', t('settings.security.arm.label'), t('settings.security.arm.hint'), t('settings.security.arm.value')), fixed('lock', t('settings.security.lock.label'), t('settings.security.lock.hint'), t('settings.security.lock.value'))] },
    { title: t('settings.security.session.title'), rows: [{ key: 'idle', label: t('settings.security.idle.label'), hint: t('settings.security.idle.hint'), type: 'number' }, fixed('token', t('settings.security.token.label'), t('settings.security.token.hint'), t('settings.security.token.value'))] },
  ], save: saver(ctx, t('settings.security.save_title'), (c) => ({ idle_timeout_minutes: num(c, 'idle') })) });
}

/**
 * Data and logs: where the audit log lives, the log level, and the analyst access.
 * @param {import('../app/context.js').AppContext} ctx @param {any} s
 */
export function dataPane(ctx, s) {
  const form = formTab({ values: { level: s.log_level }, sections: [
    { title: t('settings.data.audit.title'), note: t('settings.data.audit.note', { file: 'audit.jsonl' }), rows: [{ key: 'file', label: t('settings.data.audit.file'), type: 'static', text: s.about.audit_file }, { key: 'dir', label: t('settings.data.audit.dir'), type: 'static', text: s.about.state_dir }] },
    { title: t('settings.data.log.title'), rows: [{ key: 'level', label: t('settings.data.log.level'), hint: t('settings.data.log.hint'), type: 'select', options: LOG_LEVELS }] },
  ], save: saver(ctx, t('settings.data.save_title'), (c) => ({ log_level: c.level.to })) });
  return { el: ui.Stack({ gap: 'lg', children: [form.el, mcpSection(ctx)] }), destroy: form.destroy };
}
