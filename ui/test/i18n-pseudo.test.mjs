// Every page, drawn in the pseudo-locale, must hold none of the English the catalogue owns: any text that is still
// plain English was not moved behind t(). Data from the server (rule ids, commands, reasons) is not in the catalogue.
import { readFileSync, readdirSync } from 'node:fs';
import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { appDeps, memoryStorage, settle, spyApi } from './helpers/app.mjs';
import { createApp } from '../app/app.js';
import { PAGES } from '../app/registry.js';
import { i18n } from '../lib/i18n.js';
import en from '../i18n/en.json' with { type: 'json' };

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
/** @type {Awaited<ReturnType<typeof createApp>> | null} */ let app = null;
beforeEach(() => { dom = installDom(); clock = fakeClock(); });
afterEach(() => { app?.destroy(); app = null; i18n.setDev(false); i18n.setLocale('en'); clock.restore(); dom.restore(); });

const MIN_RUN = 6;
const ATTRS = ['title', 'aria-label', 'placeholder', 'alt'];
const SETTINGS_TABS = ['general', 'theme', 'approvals', 'security', 'data', 'about'];

/** The fixed words of each message: runs of text outside placeholders and ICU blocks, long enough to be unmistakable. */
const API_DIR = new URL('../api/', import.meta.url);
/** What the fake server says: data, in English on purpose, so a run that it also holds cannot tell data from a leak. */
const DATA = readdirSync(API_DIR).filter((f) => f.startsWith('fake-')).map((f) => readFileSync(new URL(f, API_DIR), 'utf8')).join('\n');
const RUNS = [...new Set(Object.values(en).flatMap((msg) => msg.replace(/\{[^{}]*(?:\{[^{}]*\}[^{}]*)*\}/g, '\u0000').split('\u0000')).map((s) => s.trim()).filter((s) => s.length >= MIN_RUN && /\p{L}{4}/u.test(s) && !DATA.includes(s)))];

/** @returns {string[]} Every piece of text a person could read on the page, with the attribute texts. */
function visibleTexts() {
  const out = [];
  const walker = document.createTreeWalker(document.body, 4);
  for (let n = walker.nextNode(); n; n = walker.nextNode()) out.push(n.textContent ?? '');
  for (const el of document.body.querySelectorAll('*')) for (const a of ATTRS) if (el.hasAttribute(a)) out.push(el.getAttribute(a) ?? '');
  return out.map((s) => s.trim()).filter(Boolean);
}

/** @param {string} route */
async function drawn(route) {
  // The same switch a developer uses in the address bar; the saved setting would win over anything stored.
  window.history.replaceState(null, '', `/?lang=pseudo${route}`);
  const storage = memoryStorage();
  app = await createApp({ api: spyApi().api, ...appDeps(), root: document.body, storage, pages: PAGES, languages: () => ['en'], dev: true });
  await settle();
  const texts = visibleTexts();
  app.destroy();
  app = null;
  return texts;
}

const routes = PAGES.flatMap((p) => (p.id === 'settings' ? SETTINGS_TABS.map((tab) => `#/settings?tab=${tab}`) : [`#/${p.id}`]));

for (const route of routes) {
  test(`pseudo-locale leaves no raw English on ${route}`, async () => {
    const texts = await drawn(route);
    assert.ok(texts.some((s) => s.startsWith('[')), 'the pseudo-locale is on');
    const leaks = texts.filter((s) => !s.startsWith('[') && RUNS.some((run) => s.includes(run)));
    assert.deepEqual([...new Set(leaks)], []);
  });
}

/** The language files as a browser fetches them; the presets document comes from the shared helper. */
const loadJson = async (/** @type {string} */ path) => (path.startsWith('i18n/') ? JSON.parse(readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')) : appDeps().env.loadJson());

// A plural over a slot that holds an element, or a count that is text, reads as NaN or a stray marker; these pages are
// drawn in German and Russian to catch that at the source.
for (const lang of ['de', 'ru']) {
  for (const route of routes) {
    test(`${lang} shows no NaN, undefined or stray markers on ${route}`, async () => {
      window.history.replaceState(null, '', `/?lang=${lang}${route}`);
      app = await createApp({ api: spyApi().api, ...appDeps(), env: { ...appDeps().env, loadJson }, root: document.body, storage: memoryStorage(), pages: PAGES, languages: () => ['en'], dev: true });
      await settle();
      assert.equal(document.documentElement.lang, lang);
      const joined = visibleTexts().join('\n');
      assert.doesNotMatch(joined, /NaN|undefined|\u0001|\[object/);
    });
  }
}
