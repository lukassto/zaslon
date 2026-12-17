/**
 * Entry of the dashboard: loads the stylesheets, picks the API (the server, or the fake with `?fake`) and starts the
 * app. Nothing else runs at load time.
 */
import { ui } from './index.js';
import { MANIFEST } from './manifest.js';
import { createAdminHttpApi } from './api/admin.js';
import { createHttpApi } from './api/api.js';
import { takeSessionKey } from './api/session-key.js';
import { createApp } from './app/app.js';

const BASE_SHEETS = Object.freeze(['css/layers.css', 'css/tokens.css', 'css/base.css', 'css/motion.css']);

/** @param {string} href @returns {Promise<void>} Resolves when the sheet is applied, also when it failed, so one bad file cannot block the page. */
function loadSheet(href) {
  return new Promise((resolve) => {
    const link = document.createElement('link');
    link.rel = 'stylesheet';
    link.href = new URL(href, import.meta.url).href;
    link.addEventListener('load', () => resolve());
    link.addEventListener('error', () => resolve());
    document.head.appendChild(link);
  });
}

/** @returns {Promise<{ api: import('./api/api.js').Api, admin: import('./api/admin.js').AdminApi }>} The server, or the fakes with `?fake`. */
async function pickApis() {
  if (new URLSearchParams(window.location.search).has('fake')) {
    const [{ createFakeApi }, { createFakeAdminApi }] = await Promise.all([import('./api/fake-server.js'), import('./api/fake-admin.js')]);
    return { api: createFakeApi(), admin: createFakeAdminApi() };
  }
  const csrf = takeSessionKey({ hash: window.location.hash, store: window.sessionStorage, clear: () => window.history.replaceState(null, '', window.location.pathname + window.location.search) });
  const fetchIt = window.fetch.bind(window);
  return { api: createHttpApi({ fetch: fetchIt, csrf: () => csrf, now: () => Date.now(), eventSource: (url) => new EventSource(url) }), admin: createAdminHttpApi({ fetch: fetchIt, csrf: () => csrf }) };
}

/** @returns {import('./app/services.js').Env} What only the browser can do for a page. */
function browserEnv() {
  return {
    loadJson: async (path) => (await fetch(new URL(path, import.meta.url))).json(),
    copy: (text) => void navigator.clipboard?.writeText(text),
    download(filename, text, mime) {
      const url = URL.createObjectURL(new Blob([text], { type: mime }));
      ui.Button({ label: filename, href: url, download: filename }).click();
      URL.revokeObjectURL(url);
    },
  };
}

/** @returns {{ get: (key: string) => string | null, set: (key: string, value: string) => void }} Browser-local memory that never throws. */
function storage() {
  return {
    get(key) {
      try {
        return window.localStorage.getItem(key);
      } catch {
        return null;
      }
    },
    set(key, value) {
      try {
        window.localStorage.setItem(key, value);
      } catch {
        // Private mode or a full store: the page simply forgets.
      }
    },
  };
}

await Promise.all([...BASE_SHEETS, ...MANIFEST.map((e) => `components/${e.name}/${e.name}.css`)].map(loadSheet));
await createApp({ ...(await pickApis()), env: browserEnv(), systemLight: () => window.matchMedia('(prefers-color-scheme: light)').matches, root: document.body, storage: storage(), dev: new URLSearchParams(window.location.search).has('fake') });
