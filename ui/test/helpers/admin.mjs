// A page context over the fake admin API, for the admin page tests: the AppContext with recorders for what a page reports.
import { Dialog } from '../../components/dialog/index.js';
import { createFakeAdminApi } from '../../api/fake-admin.js';
import { presetsDoc, testTheme } from './app.mjs';

/** Lets pending promises settle (the fake API answers on microtasks). */
export const settle = async (rounds = 6) => {
  for (let i = 0; i < rounds; i++) await new Promise((r) => setImmediate(r));
};

/**
 * @param {{ armed?: boolean, confirm?: boolean, failSave?: boolean, failTest?: string, params?: Record<string, string>, realDialogs?: boolean }} [options] `realDialogs` shows the real confirmation dialog instead of answering at once, for tests that type into it.
 */
export function adminContext({ armed = true, confirm = true, failSave = false, failTest = '', params = {}, realDialogs = false } = {}) {
  const store = new Map();
  /** @type {{ message: string, options: any }[]} */
  const toasts = [];
  /** @type {any[]} */
  const confirms = [];
  /** @type {{ page: string, params?: Record<string, string> }[]} */
  const visits = [];
  /** @type {{ name: string, text: string }[]} */
  const downloads = [];
  /** @type {any[]} */
  const headers = [];
  return {
    admin: createFakeAdminApi({ failSave, failTest }), theme: testTheme(), params, toasts, confirms, visits, downloads, headers,
    setHeader: (/** @type {any} */ header) => void headers.push(header),
    guard: {
      ask: async (/** @type {any} */ r) => {
        confirms.push(r);
        return realDialogs ? armed && Dialog(r).show() : armed && confirm;
      },
      prepare: (/** @type {any} */ r) => { confirms.push(r); return Dialog(r); },
      quick: () => armed,
    },
    toast: (/** @type {string} */ message, /** @type {any} */ options) => void toasts.push({ message, options }),
    storage: { get: (/** @type {string} */ k) => store.get(k) ?? null, set: (/** @type {string} */ k, /** @type {string} */ v) => store.set(k, v) },
    loadJson: async () => presetsDoc,
    languages: /** @type {string[]} */ ([]), setLanguage: async function (/** @type {string} */ v) { this.languages.push(v); },
    go: (/** @type {string} */ page, /** @type {Record<string, string>} */ p) => visits.push({ page, params: p }),
    copy: () => {}, download: (/** @type {string} */ name, /** @type {string} */ text) => downloads.push({ name, text }), onWrite: () => {},
  };
}
