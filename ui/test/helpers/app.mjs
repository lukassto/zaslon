// Shared by the page and app tests: a recorded fake API, a page context and answers for the confirmation dialog.
import { createFakeApi } from '../../api/fake.js';
import { createServices } from '../../app/services.js';
import { LOCK_MS } from '../../components/dialog/index.js';

/** Lets pending promises settle without moving the fake clock. */
export async function flush() {
  for (let i = 0; i < 20; i++) await Promise.resolve();
}

/** Like flush, and also lets a dynamic `import()` of a page finish (real I/O, not the fake clock). */
export async function settle() {
  await flush();
  await new Promise((resolve) => setImmediate(resolve));
  await flush();
}

/**
 * The fake API with every call recorded.
 * @param {Parameters<typeof createFakeApi>[0]} [options]
 */
export function spyApi(options = { live: false }) {
  const fake = createFakeApi(options);
  /** @type {[string, unknown[]][]} */
  const calls = [];
  const api = /** @type {import('../../api/api.js').Api & { emitEntry: () => import('../../api/types.js').Entry }} */ ({});
  for (const name of Object.getOwnPropertyNames(Object.getPrototypeOf(fake))) {
    if (name === 'constructor') continue;
    /** @type {any} */ (api)[name] = (/** @type {unknown[]} */ ...args) => { calls.push([name, args]); return /** @type {any} */ (fake)[name](...args); };
  }
  return { api, calls, fake };
}

/** @returns {{ get: (k: string) => string | null, set: (k: string, v: string) => void, data: Map<string, string> }} */
export function memoryStorage() {
  const data = new Map();
  return { data, get: (k) => data.get(k) ?? null, set: (k, v) => void data.set(k, v) };
}

/**
 * @param {{ api?: ReturnType<typeof spyApi>['api'], params?: Record<string, string> }} [o]
 * @returns {import('../../app/context.js').AppContext & { opened: import('../../api/types.js').Entry[], consoled: import('../../api/types.js').Entry[], went: [string, Record<string, string> | undefined][], toasts: [string, any][], services: ReturnType<typeof createServices> }}
 */
export function makeContext({ api = spyApi().api, params = {} } = {}) {
  const services = createServices({ api, storage: memoryStorage() });
  /** @type {any[]} */ const opened = [];
  /** @type {any[]} */ const consoled = [];
  /** @type {any[]} */ const went = [];
  /** @type {any[]} */ const toasts = [];
  return {
    api, params, storage: services.storage, needs: services.needs, guard: services.guard,
    go: (page, p) => void went.push([page, p]),
    openEntry: (e) => void opened.push(e),
    showInConsole: (e) => void consoled.push(e),
    toast: (m, o) => void toasts.push([m, o]),
    opened, consoled, went, toasts, services,
  };
}

/**
 * Answers the confirmation dialog that is open (or about to open): optional code, wait out the lock, press confirm.
 * @param {{ tick: (ms: number) => void }} clock
 * @param {{ code?: string }} [o]
 * @returns {Promise<string>} The error text under the dialog after the answer, empty when it closed.
 */
export async function answerDialog(clock, { code } = {}) {
  await flush();
  const dialog = /** @type {HTMLDialogElement} */ (document.querySelector('dialog.z-dialog'));
  if (!dialog) throw new Error('no dialog is open');
  const input = /** @type {HTMLInputElement | null} */ (dialog.querySelector('input'));
  if (input && code !== undefined) input.value = code;
  clock.tick(LOCK_MS);
  /** @type {HTMLButtonElement} */ (dialog.querySelector('.z-dialog__confirm')).click();
  await flush();
  return dialog.querySelector('.z-dialog__error')?.textContent ?? '';
}
