import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { appDeps, memoryStorage, settle, spyApi } from './helpers/app.mjs';
import { createFakeAdminApi } from '../api/fake-admin.js';
import '../pages/activity.js';
import { createApp } from '../app/app.js';
import { PAGES } from '../app/registry.js';
import { i18n } from '../lib/i18n.js';

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
/** @type {Awaited<ReturnType<typeof createApp>> | null} */ let app = null;
beforeEach(() => { dom = installDom(); clock = fakeClock(); window.location.hash = '#/activity'; });
afterEach(() => { app?.destroy(); app = null; i18n.setLocale('en'); clock.restore(); dom.restore(); });

/** The language files as a browser would fetch them; everything else is the presets document. */
const loadJson = async (/** @type {string} */ path) => (path.startsWith('i18n/') ? JSON.parse(readFileSync(new URL(`../${path}`, import.meta.url), 'utf8')) : appDeps().env.loadJson());

/** @param {string} language @param {string[]} [browser] @param {ReturnType<typeof memoryStorage>} [storage] */
async function boot(language, browser = ['en-US'], storage = memoryStorage()) {
  const admin = createFakeAdminApi();
  await admin.saveSettings({ language });
  app = await createApp({ api: spyApi().api, ...appDeps(), admin, env: { ...appDeps().env, loadJson }, root: document.body, storage, pages: PAGES, languages: () => browser });
  await settle();
  return storage;
}
const text = () => document.querySelector('.z-shell__view')?.textContent ?? '';

test('a saved language sets <html lang> and the day headings before the first render', async () => {
  const storage = await boot('ru');
  assert.equal(document.documentElement.lang, 'ru');
  assert.match(text(), /Сегодня|Вчера/);
  assert.equal(storage.get('zaslon-ui-language'), null, 'nothing is stored before the person changes something');
});

test('system follows the browser, and English is the fallback', async () => {
  await boot('system', ['de-AT', 'en']);
  assert.equal(document.documentElement.lang, 'de');
  assert.match(text(), /Heute|Gestern/);
});

test('changing the language renders the open page again without a reload', async () => {
  await boot('en');
  assert.match(text(), /Today|Yesterday/);
  i18n.setLocale('de');
  await settle();
  assert.match(text(), /Heute|Gestern/);
  assert.doesNotMatch(text(), /Today|Yesterday/);
});

test('a language that cannot be loaded leaves English in place', async () => {
  i18n.unload('de');
  const admin = createFakeAdminApi();
  await admin.saveSettings({ language: 'de' });
  const failing = async (/** @type {string} */ path) => { if (path.startsWith('i18n/')) throw new Error('offline'); return loadJson(path); };
  app = await createApp({ api: spyApi().api, ...appDeps(), admin, env: { ...appDeps().env, loadJson: failing }, root: document.body, storage: memoryStorage(), pages: PAGES, languages: () => ['de'] });
  await settle();
  assert.match(text(), /Today|Yesterday/);
});

test('a language change rebuilds the sidebar, the write switch and the explain drawer, and keeps their state', async () => {
  await boot('en');
  const bar = () => document.querySelector('.z-statusbar')?.textContent ?? '';
  const nav = () => document.querySelector('.z-nav')?.textContent ?? '';
  assert.match(bar(), /Read-only/);
  assert.match(nav(), /Activity/);
  i18n.register('de', JSON.parse(readFileSync(new URL('../i18n/de.json', import.meta.url), 'utf8')));
  i18n.setLocale('de');
  await settle();
  assert.match(bar(), /Nur lesen/);
  assert.match(nav(), /Aktivität/);
  assert.doesNotMatch(nav(), /Activity/);
  assert.equal(document.querySelector('.z-nav [aria-current="page"]')?.textContent?.includes('Aktivität'), true, 'the open page stays marked');
  assert.equal(document.querySelector('.z-sidebar')?.getAttribute('aria-label'), 'Hauptmenü');
  assert.match(document.querySelector('.z-drawer')?.getAttribute('aria-label') ?? '', /Erklärung/);
  assert.equal(document.querySelectorAll('.z-sidebar').length, 1, 'the old sidebar is gone');
});
