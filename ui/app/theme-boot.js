/** Starts the live theme from the saved settings, so the Settings page edits what the server serves. */
import { PRESETS_URL, createTheme } from '../lib/theme.js';

/** What the theme starts from when the settings cannot be read. */
const DEFAULT_STATE = Object.freeze({ preset: 'gate', mode: 'dark', density: 'default', motion: 'full', appName: 'Zaslon', tokens: Object.freeze({}), logo: null });

/**
 * @param {{ admin: import('../api/admin.js').AdminApi, loadJson: import('./context.js').AppContext['loadJson'], root: HTMLElement, systemLight: () => boolean, settings?: Promise<any> }} o
 * @returns {Promise<ReturnType<typeof createTheme>>}
 */
export async function bootTheme({ admin, loadJson, root, systemLight, settings: read = admin.settings().catch(() => null) }) {
  const [doc, settings] = await Promise.all([loadJson(PRESETS_URL), read]);
  const t = settings?.theme;
  const initial = t ? { preset: t.preset, mode: t.mode, density: t.density, motion: t.motion, appName: t.app_name, tokens: t.tokens ?? {}, logo: null } : DEFAULT_STATE;
  return createTheme({ root, presets: doc.presets, initial, systemLight });
}
