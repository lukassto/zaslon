/**
 * The dashboard's translation runtime: no library, no build step. English is bundled and is the source of truth; German
 * and Russian load on demand. A key missing in the active locale falls back to English per key, and the page never
 * shows a raw key. Messages use the ICU subset of `i18n-message.js`.
 */
import en from '../i18n/en.json' with { type: 'json' };
import { MessageSyntaxError, parseMessage, renderNodes } from './i18n-message.js';

/** Locales with a catalogue, in the order Settings lists them. */
export const LOCALES = Object.freeze(['en', 'de', 'ru']);
/** What the `language` setting may hold. */
export const LANGUAGE_SETTINGS = Object.freeze(['system', ...LOCALES]);
/** The layout-test locale: English text with accents, padding and brackets. Only offered in dev and fake mode. */
export const PSEUDO = 'pseudo';
/** Names are shown in their own language so a reader can always find theirs. */
const NATIVE_NAMES = Object.freeze({ en: 'English', de: 'Deutsch', ru: 'Русский' });
/** The tag `Intl` gets: English keeps the British forms the dashboard always showed. */
const INTL_TAGS = Object.freeze({ en: 'en-GB', de: 'de-DE', ru: 'ru-RU', [PSEUDO]: 'en-GB' });
const ACCENTS = Object.freeze({ a: 'á', b: 'ƀ', c: 'ç', d: 'ð', e: 'é', f: 'ƒ', g: 'ĝ', h: 'ĥ', i: 'í', j: 'ĵ', k: 'ķ', l: 'ĺ', m: 'ɱ', n: 'ñ', o: 'ö', p: 'þ', r: 'ŕ', s: 'š', t: 'ţ', u: 'ü', v: 'ṽ', w: 'ŵ', y: 'ý', z: 'ž' });
/** About 40 percent more text than English, the longest German and Russian strings come close. */
const PSEUDO_GROWTH = 0.4;

/** @typedef {Record<string, string>} Catalogue */

/** @param {string} s @returns {string} */
const accent = (s) => s.replace(/[a-z]/gi, (ch) => (ch === ch.toLowerCase() ? ACCENTS[/** @type {keyof typeof ACCENTS} */ (ch)] : (ACCENTS[/** @type {keyof typeof ACCENTS} */ (ch.toLowerCase())] ?? ch).toUpperCase()));

/** @param {string} s @returns {string} */
const pseudo = (s) => `[${accent(s)}${'~'.repeat(Math.ceil(s.length * PSEUDO_GROWTH))}]`;

/**
 * Which locale a setting means: a fixed choice, or `system`, the first browser language this build speaks.
 * @param {string} setting
 * @param {readonly string[]} browserLanguages
 * @param {boolean} [dev] Whether the pseudo-locale may be chosen.
 * @returns {string}
 */
export function detectLocale(setting, browserLanguages, dev = false) {
  if (setting === PSEUDO && dev) return PSEUDO;
  if (LOCALES.includes(setting)) return setting;
  for (const tag of browserLanguages) {
    const base = tag.toLowerCase().split('-')[0];
    if (LOCALES.includes(base)) return base;
  }
  return 'en';
}

/**
 * Parsing and number rules, apart from the state of the active locale.
 * @param {Map<string, Catalogue>} catalogues
 * @param {(problem: string) => void} warn
 */
function createLookup(catalogues, warn) {
  /** @type {Map<string, import('./i18n-message.js').Node[]>} */
  const parsed = new Map();
  return {
    /** @param {string} locale @param {string} key @returns {import('./i18n-message.js').Node[] | null} The parsed message, cached; null when the locale has none or it does not parse. */
    tree(locale, key) {
      const src = catalogues.get(locale)?.[key];
      if (src === undefined) return null;
      const id = `${locale}\0${key}`;
      let found = parsed.get(id);
      if (!found) {
        try {
          found = parseMessage(src);
        } catch (e) {
          if (!(e instanceof MessageSyntaxError)) throw e;
          warn(`${locale}/${key}: ${e.message}`);
          return null;
        }
        parsed.set(id, found);
      }
      return found;
    },
    forget(/** @type {string} */ locale) {
      for (const id of [...parsed.keys()]) if (id.startsWith(`${locale}\0`)) parsed.delete(id);
    },
    /** @param {string} locale @returns {import('./i18n-message.js').Env} */
    env(locale) {
      const rules = new Intl.PluralRules(locale === PSEUDO ? 'en' : locale);
      const numbers = new Intl.NumberFormat(INTL_TAGS[/** @type {keyof typeof INTL_TAGS} */ (locale)] ?? 'en-GB');
      return { plural: (n) => rules.select(n), number: (n) => numbers.format(n), text: (s) => (locale === PSEUDO ? accent(s) : s) };
    },
  };
}

/**
 * @param {{ bundled?: Record<string, Catalogue> }} [options] Catalogues that are there from the start.
 */
export function createI18n({ bundled = { en } } = {}) {
  /** @type {Map<string, Catalogue>} */
  const catalogues = new Map(Object.entries(bundled));
  /** @type {Set<() => void>} */
  const listeners = new Set();
  const warned = new Set();
  let active = 'en';
  let dev = false;

  /** @param {string} problem */
  function warn(problem) {
    if (!dev || warned.has(problem)) return;
    warned.add(problem);
    console.warn(`i18n: ${problem}`);
  }
  const lookup = createLookup(catalogues, warn);

  /** @param {string} key @param {Record<string, unknown>} [params] @returns {string} */
  function t(key, params = {}) {
    const chain = active === 'en' ? ['en'] : [active, 'en'];
    for (const locale of chain) {
      const found = lookup.tree(locale === PSEUDO ? 'en' : locale, key);
      if (!found) continue;
      const text = renderNodes(found, { params, env: lookup.env(locale), missing: (name) => warn(`${key}: parameter "${name}" is missing`) });
      return locale === PSEUDO ? pseudo(text) : text;
    }
    warn(`${key}: no such key`);
    return dev ? key : '';
  }

  return {
    t,
    /** @param {string} locale @param {unknown} dict Only string values are kept, so a wrong file cannot inject anything else. */
    register(locale, dict) {
      const own = Object.fromEntries(Object.entries(dict && typeof dict === 'object' ? dict : {}).filter(([, v]) => typeof v === 'string'));
      catalogues.set(locale, /** @type {Catalogue} */ (own));
      lookup.forget(locale);
    },
    /** @param {string} locale Drops a loaded catalogue, so a test can start from the bundled English. */
    unload(locale) {
      if (locale !== 'en') catalogues.delete(locale);
    },
    has: (/** @type {string} */ locale) => catalogues.has(locale) || locale === PSEUDO,
    locale: () => active,
    /** The tag for `Intl` formatters. */
    intl: () => INTL_TAGS[/** @type {keyof typeof INTL_TAGS} */ (active)] ?? 'en-GB',
    /** @param {string} locale Sets the language of the page and tells the listeners; an unknown locale means English. */
    setLocale(locale) {
      const next = LOCALES.includes(locale) || (locale === PSEUDO && dev) ? locale : 'en';
      if (typeof document !== 'undefined') document.documentElement.lang = next === PSEUDO ? 'en-XA' : next;
      if (next === active) return;
      active = next;
      for (const fn of [...listeners]) fn();
    },
    onChange(/** @type {() => void} */ fn) {
      listeners.add(fn);
      return () => void listeners.delete(fn);
    },
    setDev(/** @type {boolean} */ on) { dev = on; },
    isDev: () => dev,
  };
}

/** The one instance the dashboard uses. */
export const i18n = createI18n();
/** @param {string} key @param {Record<string, unknown>} [params] @returns {string} */
export const t = (key, params) => i18n.t(key, params);

/**
 * The entries of the language picker: the system default, then each language in its own name.
 * @returns {{ value: string, label: string }[]}
 */
export function languageChoices() {
  return [
    { value: 'system', label: t('language.system') },
    ...LOCALES.map((value) => ({ value, label: NATIVE_NAMES[/** @type {keyof typeof NATIVE_NAMES} */ (value)] })),
    ...(i18n.isDev() ? [{ value: PSEUDO, label: 'Pseudo (layout test)' }] : []),
  ];
}
