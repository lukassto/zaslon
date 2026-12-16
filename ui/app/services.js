/** The things every part of the app shares: toasts, navigation, the write guard, the Needs-you store and the admin API. */
import { ui } from '../index.js';
import { formatHash } from './router.js';
import { Guard } from './guard.js';
import { NeedsStore } from './needs.js';

/** @typedef {import('./context.js').AppContext} AppContext */

/**
 * @typedef {object} Env What only the browser can do; tests pass plain recorders.
 * @property {AppContext['loadJson']} loadJson
 * @property {AppContext['copy']} copy
 * @property {AppContext['download']} download
 *
 * @typedef {object} Services
 * @property {import('../api/api.js').Api} api
 * @property {import('../api/admin.js').AdminApi} admin
 * @property {AppContext['theme']} theme
 * @property {Env} env
 * @property {{ get: (key: string) => string | null, set: (key: string, value: string) => void }} storage
 * @property {import('./context.js').AppContext['toast']} toast
 * @property {import('./context.js').AppContext['go']} go
 * @property {Guard} guard
 * @property {NeedsStore} needs
 * @property {(armbar: ReturnType<typeof ui.Armbar>) => void} bindArmbar The guard drives the switch once the frame has built it.
 * @property {(setting: string) => Promise<void>} setLanguage Applies a saved `language` setting at once: loads its catalogue and renders the page again.
 * @property {() => void} destroy
 */

/**
 * @param {{ api: import('../api/api.js').Api, admin: Services['admin'], theme: Services['theme'], env: Env, storage: Services['storage'], language?: { apply: (setting: string) => Promise<void> } }} o
 * @returns {Services}
 */
export function createServices({ api, admin, theme, env, storage, language = { apply: async () => {} } }) {
  const toasts = ui.Toasts();
  document.body.appendChild(toasts.el);
  /** @type {import('./context.js').AppContext['toast']} */
  const toast = (message, options) => void toasts.show(message, options);
  /** @type {ReturnType<typeof ui.Armbar> | null} */ let armbar = null;
  const guard = new Guard({ api, toast, view: { setArmed: (a) => armbar?.setArmed(a), setIdle: (t) => armbar?.setIdle(t), nudge: () => armbar?.nudge() } });
  const needs = new NeedsStore(api, { onFail: (m) => toast(m, { kind: 'warn' }), onGrace: (until) => guard.noteGrace(until) });
  return {
    api,
    admin,
    theme,
    env,
    storage,
    toast,
    guard,
    needs,
    bindArmbar: (bar) => { armbar = bar; },
    go(page, params = {}) {
      const next = formatHash(page, params);
      if (window.location.hash === next) window.dispatchEvent(new window.HashChangeEvent('hashchange'));
      else window.location.hash = next;
    },
    setLanguage: (setting) => language.apply(setting),
    destroy: () => toasts.el.remove(),
  };
}
