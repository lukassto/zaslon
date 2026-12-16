import { setThemeVar } from './dom.js';
import { t } from './i18n.js';
import { COLOR_TOKENS, exportTheme, importTheme } from './themefile.js';

/** Where the front end ships the theme presets, relative to its root. */
export const PRESETS_URL = 'pages/presets.json';

/**
 * @typedef {object} Preset
 * @property {string} id
 * @property {string} name
 * @property {string} note
 * @property {string} appName
 * @property {string} mode
 * @property {string} density
 * @property {string} motion
 * @property {string} themePrefix Prefix of the token theme (`data-theme`), empty for the default one.
 * @property {Record<'dark' | 'light', Record<string, string>>} palettes Colours per mode, for tiles and the colour panel.
 *
 * @typedef {import('./themefile.js').ThemeState & { logo: string | null }} State
 */

/**
 * The presets file keeps ids and colours; the name and note of each preset live in the catalogue. Getters, so a tile
 * shows the active language whenever it is drawn.
 * @param {any} doc The parsed presets file.
 * @returns {any} The same document with `name` and `note` looked up.
 */
export function localizePresets(doc) {
  const presets = (doc.presets ?? []).map((/** @type {{ id: string }} */ p) => Object.defineProperties({ ...p }, {
    name: { enumerable: true, get: () => t(`presets.${p.id}.name`) },
    note: { enumerable: true, get: () => t(`presets.${p.id}.note`) },
  }));
  return { ...doc, presets };
}

/**
 * The live theme: applies a state to the root element and keeps the saved snapshot to compare with.
 * Every change shows at once in this browser; saving is a separate, confirmed write.
 * @param {{ root: HTMLElement, presets: readonly Preset[], initial: State, systemLight: () => boolean }} options
 */
export function createTheme({ root, presets, initial, systemLight }) {
  /** @type {State} */
  let state = { ...initial, tokens: { ...initial.tokens } };
  let saved = JSON.stringify(state);
  /** @type {Set<() => void>} */
  const listeners = new Set();
  /** @param {string} id */
  const presetOf = (id) => presets.find((p) => p.id === id) ?? presets[0];
  const resolved = () => (state.mode === 'system' ? (systemLight() ? 'light' : 'dark') : state.mode);

  function apply() {
    const p = presetOf(state.preset);
    root.dataset.theme = `${p.themePrefix}${resolved()}`;
    if (state.density === 'default') delete root.dataset.density;
    else root.dataset.density = state.density;
    root.dataset.motion = state.motion;
    for (const token of Object.values(COLOR_TOKENS)) setThemeVar(root, token, state.tokens[token] ?? null);
    for (const fn of listeners) fn();
  }
  /** @param {Partial<State>} patch */
  function update(patch) {
    state = { ...state, ...patch };
    apply();
  }
  apply();
  return {
    get: () => state,
    resolvedMode: resolved,
    presets: () => presets,
    preset,
    setMode: (/** @type {string} */ mode) => update({ mode }),
    setDensity: (/** @type {string} */ density) => update({ density }),
    setMotion: (/** @type {string} */ motion) => update({ motion }),
    setAppName: (/** @type {string} */ appName) => update({ appName: appName.replace(/[<>]/g, '').slice(0, 24) }),
    setLogo: (/** @type {string | null} */ logo) => update({ logo }),
    /** @param {keyof typeof COLOR_TOKENS} key @param {string} hex */
    setColor: (key, hex) => update({ tokens: { ...state.tokens, [COLOR_TOKENS[key]]: hex } }),
    /** The colour a key has right now: the override, or the preset's own value for the shown mode. */
    color: (/** @type {keyof typeof COLOR_TOKENS} */ key) => state.tokens[COLOR_TOKENS[key]] ?? presetOf(state.preset).palettes[/** @type {'dark' | 'light'} */ (resolved())][key],
    reset: () => preset(state.preset),
    exportText: () => exportTheme(state),
    importText(/** @type {string} */ text) {
      const r = importTheme(text, presets.map((p) => p.id));
      if (r.ok) update({ ...r.theme });
      return r;
    },
    /** Number of settings that differ from the saved theme. */
    changes() {
      const was = JSON.parse(saved);
      return Object.keys(state).filter((k) => k !== 'tokens' && JSON.stringify(/** @type {any} */ (state)[k]) !== JSON.stringify(was[k])).length + [...new Set([...Object.keys(state.tokens), ...Object.keys(was.tokens)])].filter((k) => was.tokens[k] !== state.tokens[k]).length;
    },
    markSaved() {
      saved = JSON.stringify(state);
      for (const fn of listeners) fn();
    },
    discard() {
      update(JSON.parse(saved));
    },
    onChange(/** @type {() => void} */ fn) {
      listeners.add(fn);
      return () => listeners.delete(fn);
    },
  };
  /** @param {string} id */
  function preset(id) {
    const p = presetOf(id);
    update({ preset: p.id, mode: p.mode, density: p.density, motion: p.motion, appName: p.appName, tokens: {}, logo: null });
  }
}
