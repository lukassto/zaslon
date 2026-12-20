// Shared by the page and app tests: a recorded fake API, a page context and answers for the confirmation dialog.
import { readFileSync } from 'node:fs';
import { createFakeAdminApi } from '../../api/fake-admin.js';
import { createFakeApi } from '../../api/fake-server.js';
import { createTheme } from '../../lib/theme.js';
import { createServices } from '../../app/services.js';
import { setWriteGate } from '../../lib/writegate.js';
import { LOCK_MS } from '../../components/dialog/index.js';

export const presetsDoc = JSON.parse(readFileSync(new URL('../../pages/presets.json', import.meta.url), 'utf8'));

/** @returns {ReturnType<typeof createTheme>} The live theme on the default look, as a fresh app starts it. */
export const testTheme = () => createTheme({ root: document.documentElement, presets: presetsDoc.presets, initial: { preset: 'gate', mode: 'dark', density: 'default', motion: 'full', appName: 'Zaslon', tokens: {}, logo: null }, systemLight: () => false });

/** What only the browser provides, as plain recorders. */
export function testEnv() {
  /** @type {{ name: string, text: string }[]} */
  const downloads = [];
  /** @type {string[]} */
  const copies = [];
  return { downloads, copies, loadJson: async () => presetsDoc, copy: (/** @type {string} */ t) => void copies.push(t), download: (/** @type {string} */ name, /** @type {string} */ text) => void downloads.push({ name, text }) };
}

/** The parts `createApp` needs besides the API: the admin fake, the browser stand-ins and the system look. */
export const appDeps = () => ({ admin: createFakeAdminApi(), env: testEnv(), systemLight: () => false });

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
  const api = /** @type {import('../../api/api.js').Api & { emitEntry: () => import('../../api/types.js').WireEvent }} */ ({ emitEntry: fake.emitEntry });
  for (const name of Object.keys(fake)) {
    if (typeof (/** @type {any} */ (fake)[name]) !== 'function' || name === 'emitEntry') continue;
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
 * @returns {import('../../app/context.js').AppContext & { opened: import('../../api/types.js').Entry[], consoled: import('../../api/types.js').Entry[], went: [string, Record<string, string> | undefined][], headers: (import('../../components/pageheader/pageheader.js').PageHeaderProps | null)[], toasts: [string, any][], services: ReturnType<typeof createServices> }}
 */
export function makeContext({ api = spyApi().api, params = {} } = {}) {
  const env = testEnv();
  const services = createServices({ api, admin: createFakeAdminApi(), theme: testTheme(), env, storage: memoryStorage() });
  // Page tests click write buttons to see what they do; the "Changes are off" dialog has its own tests.
  setWriteGate(null);
  /** @type {any[]} */ const opened = [];
  /** @type {any[]} */ const consoled = [];
  /** @type {any[]} */ const went = [];
  /** @type {any[]} */ const toasts = [];
  /** @type {any[]} */ const headers = [];
  return {
    api, admin: services.admin, theme: services.theme, params, storage: services.storage, needs: services.needs, guard: services.guard,
    loadJson: env.loadJson, copy: env.copy, download: env.download, onWrite: () => {},
    go: (page, p) => void went.push([page, p]),
    setHeader: (header) => void headers.push(header),
    openEntry: (e) => void opened.push(e),
    showInConsole: (e) => void consoled.push(e),
    toast: (m, o) => void toasts.push([m, o]),
    opened, consoled, went, toasts, headers, services,
  };
}

/**
 * Answers the confirmation dialog that is open (or about to open): wait out the lock, press confirm.
 * @param {{ tick: (ms: number) => void }} clock
 * @returns {Promise<string>} The error text under the dialog after the answer, empty when it closed.
 */
export async function answerDialog(clock) {
  await flush();
  const dialog = /** @type {HTMLDialogElement} */ (document.querySelector('dialog.z-dialog'));
  if (!dialog) throw new Error('no dialog is open');
  clock.tick(LOCK_MS);
  /** @type {HTMLButtonElement} */ (dialog.querySelector('.z-dialog__confirm')).click();
  await flush();
  return dialog.querySelector('.z-dialog__error')?.textContent ?? '';
}
