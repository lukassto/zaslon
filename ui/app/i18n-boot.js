/** Starts the language from the saved setting and keeps it in step when Settings changes it. */
import { LANGUAGE_SETTINGS, PSEUDO, detectLocale, i18n } from '../lib/i18n.js';

/** Browser-local copy of the setting, used when the server's settings cannot be read. */
const STORAGE_KEY = 'zaslon-ui-language';

/**
 * @param {{ language: string | undefined, loadJson: import('./context.js').AppContext['loadJson'], storage: import('./services.js').Services['storage'], languages: () => readonly string[], dev: boolean, override?: string | null }} o
 * @returns {Promise<{ apply: (setting: string) => Promise<void>, setting: () => string }>}
 */
export async function bootI18n({ language, loadJson, storage, languages, dev, override = null }) {
  i18n.setDev(dev);
  const known = (/** @type {string | null | undefined} */ v) => (v && (LANGUAGE_SETTINGS.includes(v) || (dev && v === PSEUDO)) ? v : null);
  let current = known(override) ?? known(language) ?? known(storage.get(STORAGE_KEY)) ?? 'system';

  /** @param {string} setting */
  async function apply(setting, remember = true) {
    const locale = detectLocale(setting, languages(), dev);
    if (locale !== 'en' && locale !== PSEUDO && !i18n.has(locale)) {
      try {
        i18n.register(locale, await loadJson(`i18n/${locale}.json`));
      } catch {
        // The catalogue could not be read: English per key is the designed fallback, so the page still works.
      }
    }
    current = setting;
    // Only a choice made in Settings is remembered, so a fresh browser stores nothing until the person changes something.
    if (remember && !override) storage.set(STORAGE_KEY, setting);
    i18n.setLocale(i18n.has(locale) ? locale : 'en');
  }

  await apply(current, false);
  return { apply: (/** @type {string} */ setting) => apply(setting), setting: () => current };
}
