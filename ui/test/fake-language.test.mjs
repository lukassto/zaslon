import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { installDom, fakeClock } from './helpers/dom.mjs';
import { createFakeServer } from '../api/fake-server.js';
import { i18n } from '../lib/i18n.js';

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => { dom = installDom(); clock = fakeClock(); });
afterEach(() => { i18n.setLocale('en'); clock.restore(); dom.restore(); });

/** @param {ReturnType<typeof createFakeServer>} server @param {string} path */
const get = async (server, path) => (await server.fetch(path, { method: 'GET', headers: { 'X-Zaslon-CSRF': 't' } })).json();

test('the fake words its needs, health and learn texts in the language of the request', { timeout: 20000 }, async () => {
  const server = createFakeServer({ live: false });
  const en = await get(server, '/api/v1/needs-you');
  const de = await get(server, '/api/v1/needs-you?lang=de');
  const ru = await get(server, '/api/v1/needs-you?lang=ru');
  assert.equal(de.items.length, en.items.length);
  assert.match(en.items.find((/** @type {any} */ n) => n.kind === 'learn_suggestion').title, /^You allowed/);
  assert.match(de.items.find((/** @type {any} */ n) => n.kind === 'learn_suggestion').title, /^Du hast „/);
  assert.match(ru.items.find((/** @type {any} */ n) => n.kind === 'learn_suggestion').title, /^Вы разрешили «/);
  assert.equal(de.items[0].evidence[0].label, 'Geltungsbereich');
  assert.equal(ru.items[0].evidence[0].label, 'Область действия');
  // Codes and ids are never translated.
  assert.deepEqual(de.items.map((/** @type {any} */ n) => n.id), en.items.map((/** @type {any} */ n) => n.id));
  assert.equal(de.items.at(-1).evidence[1].value, 'fail');
  assert.match((await get(server, '/api/v1/health?lang=de')).checks.find((/** @type {any} */ c) => c.id === 'host.hook.pre').message, /kein Zaslon-Hook registriert/);
  assert.match((await get(server, '/api/v1/health?lang=ru')).checks.find((/** @type {any} */ c) => c.id === 'host.hook.pre').message, /Hook Zaslon не зарегистрирован/);
  assert.match((await get(server, '/api/v1/learn?lang=de')).suggestions[0].why_suggested.text, /erlaubt/);
});

test('without a lang parameter the fake answers in the language the page shows, and an unknown one is English', { timeout: 20000 }, async () => {
  const server = createFakeServer({ live: false });
  i18n.setLocale('de');
  assert.match((await get(server, '/api/v1/health')).checks[0].message, /registriert/);
  assert.match((await get(server, '/api/v1/health?lang=xx')).checks[0].message, /registriert/);
  assert.match((await get(server, '/api/v1/health?lang=en')).checks[0].message, /^Hook registered/);
  i18n.setLocale('en');
  assert.match((await get(server, '/api/v1/health')).checks[0].message, /^Hook registered/);
});

test('the fake words the description of a built-in rule in the language of the request and leaves user rules alone', { timeout: 20000 }, async () => {
  const server = createFakeServer({ live: false });
  const summary = (/** @type {any} */ list, /** @type {string} */ id) => list.rules.find((/** @type {any} */ r) => r.id === id).summary;
  assert.equal(summary(await get(server, '/api/v1/rules'), 'git.reset-hard'), 'Discards uncommitted work.');
  assert.match(summary(await get(server, '/api/v1/rules?lang=de'), 'git.reset-hard'), /Änderungen/);
  assert.match(summary(await get(server, '/api/v1/rules?lang=ru'), 'git.reset-hard'), /изменения/);
  assert.equal(summary(await get(server, '/api/v1/rules?lang=de'), 'user.make-test'), 'My make targets are safe.');
  const detail = await get(server, '/api/v1/rules/git.reset-hard?lang=ru');
  assert.match(detail.reason, /изменения/);
  assert.match(detail.yaml, /^id: git\.reset-hard/);
  assert.equal((await get(server, '/api/v1/rules/git.reset-hard')).reason, 'Discards uncommitted work.');
});

test('the health checks and their cards are the doctor texts in the language of the request, English as the fallback', { timeout: 20000 }, async () => {
  const server = createFakeServer({ live: false });
  const check = (/** @type {any} */ h) => h.checks.find((/** @type {any} */ c) => c.id === 'host.hook.pre');
  const card = (/** @type {any} */ n) => n.items.find((/** @type {any} */ i) => i.ref.id === 'host.hook.pre');
  const en = { health: check(await get(server, '/api/v1/health')), card: card(await get(server, '/api/v1/needs-you')) };
  assert.equal(en.health.message, 'no Zaslon hook is registered, so Claude Code runs this tool event unguarded.');
  assert.equal(en.health.fix, 'zaslon init', 'the box holds the command alone');
  assert.equal(en.health.fix_note, 'Run zaslon init.');
  for (const [lang, detail, fix] of [['de', /^Es ist kein Zaslon-Hook registriert/, /^Führe zaslon init aus\.$/], ['ru', /^Hook Zaslon не зарегистрирован/, /^Выполните zaslon init\.$/]]) {
    const h = check(await get(server, `/api/v1/health?lang=${lang}`));
    assert.match(h.message, detail);
    assert.equal(h.fix, 'zaslon init', 'the fix is the command in every language');
    assert.match(h.fix_note, fix);
    const c = card(await get(server, `/api/v1/needs-you?lang=${lang}`));
    assert.match(c.detail, detail);
    assert.ok(c.title.startsWith('host.hook.pre: '), 'the check id stays a code in the title');
    assert.equal(c.evidence.find((/** @type {any} */ r) => r.value === h.fix_note)?.value, h.fix_note, 'the card shows the fix of the check');
    assert.equal(c.ref.id, en.card.ref.id, 'ids are never translated');
  }
  // A language without a table is answered in English.
  assert.equal(check(await get(server, '/api/v1/health?lang=fr')).message, en.health.message);
});
