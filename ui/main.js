/**
 * Entry of the dashboard: loads the stylesheets, picks the API (the server, or the fake with `?fake`) and starts the
 * app. Nothing else runs at load time.
 */
import { MANIFEST } from './manifest.js';
import { createHttpApi } from './api/api.js';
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

/** @returns {Promise<import('./api/api.js').Api>} */
async function pickApi() {
  if (new URLSearchParams(window.location.search).has('fake')) return (await import('./api/fake-server.js')).createFakeApi();
  const csrf = document.querySelector('meta[name="zaslon-csrf"]')?.getAttribute('content') ?? '';
  return createHttpApi({ fetch: window.fetch.bind(window), csrf: () => csrf, now: () => Date.now(), eventSource: (url) => new EventSource(url) });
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
await createApp({ api: await pickApi(), root: document.body, storage: storage() });
