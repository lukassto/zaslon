/** The things every part of the app shares: toasts, navigation, the write guard, the Needs-you store and the admin API. */
import { ui } from '../index.js';
import { formatHash } from './router.js';
import { Guard } from './guard.js';
import { NeedsStore } from './needs.js';
import { setWriteGate } from '../lib/writegate.js';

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
 * @property {(view: import('./guard.js').GuardView) => void} bindWriteView The guard drives the write switch and the banner once the frame has built them.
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
  /** @type {import('./guard.js').GuardView | null} */ let writeView = null;
  const guard = new Guard({ api, toast, view: { setArmed: (a) => writeView?.setArmed(a), setIdle: (t) => writeView?.setIdle(t), nudge: () => writeView?.nudge() } });
  // A write button asks the guard what to do while changes are off, so the dialog and the resume live in one place.
  setWriteGate({ armed: () => guard.isArmed(), need: (resume) => void guard.need(resume) });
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
    bindWriteView: (view) => { writeView = view; },
    go(page, params = {}) {
      const next = formatHash(page, params);
      if (window.location.hash === next) window.dispatchEvent(new window.HashChangeEvent('hashchange'));
      else window.location.hash = next;
    },
    setLanguage: (setting) => language.apply(setting),
    destroy() {
      setWriteGate(null);
      toasts.el.remove();
    },
  };
}
