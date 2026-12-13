/** The things every part of the app shares: toasts, navigation, the write guard and the Needs-you store. */
import { ui } from '../index.js';
import { formatHash } from './router.js';
import { Guard } from './guard.js';
import { NeedsStore } from './needs.js';

/**
 * @typedef {object} Services
 * @property {import('../api/api.js').Api} api
 * @property {{ get: (key: string) => string | null, set: (key: string, value: string) => void }} storage
 * @property {import('./context.js').AppContext['toast']} toast
 * @property {import('./context.js').AppContext['go']} go
 * @property {Guard} guard
 * @property {NeedsStore} needs
 * @property {(armbar: ReturnType<typeof ui.Armbar>) => void} bindArmbar The guard drives the switch once the frame has built it.
 * @property {() => void} destroy
 */

/**
 * @param {{ api: import('../api/api.js').Api, storage: Services['storage'] }} o
 * @returns {Services}
 */
export function createServices({ api, storage }) {
  const toasts = ui.Toasts();
  document.body.appendChild(toasts.el);
  /** @type {import('./context.js').AppContext['toast']} */
  const toast = (message, options) => void toasts.show(message, options);
  /** @type {ReturnType<typeof ui.Armbar> | null} */ let armbar = null;
  const guard = new Guard({ api, toast, view: { setArmed: (a) => armbar?.setArmed(a), setIdle: (t) => armbar?.setIdle(t), nudge: () => armbar?.nudge() } });
  return {
    api,
    storage,
    toast,
    guard,
    needs: new NeedsStore(api, { onFail: (m) => toast(m, { kind: 'warn' }), onGrace: (until) => guard.noteGrace(until) }),
    bindArmbar: (bar) => { armbar = bar; },
    go(page, params = {}) {
      const next = formatHash(page, params);
      if (window.location.hash === next) window.dispatchEvent(new window.HashChangeEvent('hashchange'));
      else window.location.hash = next;
    },
    destroy: () => toasts.el.remove(),
  };
}
