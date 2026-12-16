/**
 * The theme file as text: what Export shows and Import reads. Plain `key: value` lines and one `tokens:` block.
 * Import checks every key and value, so a pasted file can only set known colour tokens to colours.
 */
import { t } from './i18n.js';

/** Palette keys of the Advanced colours panel and the semantic token each one sets. */
export const COLOR_TOKENS = Object.freeze({
  bg: '--c-bg', surface: '--c-surface', surface2: '--c-surface-2', border: '--c-border',
  text: '--c-text', text2: '--c-text-2', text3: '--c-text-3',
  accent: '--c-accent', accentInk: '--c-accent-ink', signal: '--c-signal', signalInk: '--c-signal-ink',
  allow: '--c-allow', ask: '--c-ask', askInk: '--c-ask-ink', deny: '--c-deny', denyInk: '--c-deny-ink',
});
export const MODES = Object.freeze(['dark', 'light', 'system']);
export const DENSITIES = Object.freeze(['compact', 'default', 'roomy']);
export const MOTIONS = Object.freeze(['full', 'reduced', 'off']);
export const HEX = /^#[0-9a-fA-F]{6}([0-9a-fA-F]{2})?$/;
const NAME_MAX = 24;
/** @type {Set<string>} */
const TOKEN_NAMES = new Set(Object.values(COLOR_TOKENS));

/**
 * @typedef {object} ThemeState
 * @property {string} preset
 * @property {string} mode
 * @property {string} density
 * @property {string} motion
 * @property {string} appName
 * @property {Readonly<Record<string, string>>} tokens Overrides on top of the preset, by token name.
 */

/** @param {ThemeState} t @returns {string} */
export function exportTheme(t) {
  const tokens = Object.entries(t.tokens).sort(([a], [b]) => a.localeCompare(b)).map(([k, v]) => `  ${k}: '${v}'`);
  return ['version: 1', `preset: ${t.preset}`, `mode: ${t.mode}`, `density: ${t.density}`, `motion: ${t.motion}`, `app_name: ${t.appName}`, 'tokens:', ...tokens].join('\n');
}

/**
 * @param {string} text
 * @param {readonly string[]} presets Known preset ids.
 * @returns {{ ok: true, theme: ThemeState } | { ok: false, error: string }}
 */
export function importTheme(text, presets) {
  /** @type {Record<string, string>} */
  const top = {};
  /** @type {Record<string, string>} */
  const tokens = {};
  let inTokens = false;
  for (const [i, raw] of text.split('\n').entries()) {
    if (!raw.trim() || raw.trim().startsWith('#')) continue;
    const m = /^(\s*)([-a-z_0-9]+):\s*(.*)$/.exec(raw);
    if (!m) return { ok: false, error: t('theme.error.line_format', { line: i + 1 }) };
    const value = m[3].trim().replace(/^'(.*)'$/, '$1').replace(/^"(.*)"$/, '$1');
    if (m[1] && inTokens) {
      const bad = tokenError(m[2], value);
      if (bad) return { ok: false, error: t('theme.error.line', { line: i + 1, problem: bad }) };
      tokens[m[2]] = value;
    } else {
      inTokens = m[2] === 'tokens';
      if (!inTokens) top[m[2]] = value;
    }
  }
  const bad = checkTop(top, presets);
  return bad ? { ok: false, error: bad } : { ok: true, theme: { preset: top.preset, mode: top.mode, density: top.density, motion: top.motion, appName: top.app_name, tokens } };
}

/** @param {string} name @param {string} value @returns {string | null} */
function tokenError(name, value) {
  if (!TOKEN_NAMES.has(name)) return t('theme.error.not_token', { name });
  return HEX.test(value) ? null : t('theme.error.needs_hex', { name });
}

/** @param {Record<string, string>} top @param {readonly string[]} presets @returns {string | null} */
function checkTop(top, presets) {
  if (top.version !== '1') return t('theme.error.version');
  if (!presets.includes(top.preset)) return t('theme.error.preset', { preset: top.preset ?? '' });
  if (!MODES.includes(top.mode)) return t('theme.error.mode');
  if (!DENSITIES.includes(top.density)) return t('theme.error.density');
  if (!MOTIONS.includes(top.motion)) return t('theme.error.motion');
  if (!top.app_name || top.app_name.length > NAME_MAX || /[<>]/.test(top.app_name)) return t('theme.error.app_name', { max: NAME_MAX });
  return null;
}
