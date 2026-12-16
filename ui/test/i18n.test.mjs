import { test, beforeEach, afterEach, mock } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { MessageSyntaxError, parseMessage } from '../lib/i18n-message.js';
import { PSEUDO, createI18n, detectLocale, i18n, languageChoices, t } from '../lib/i18n.js';
import { checkAll, checkGlossary, checkMessage, checkUsage } from '../scripts/check-i18n.mjs';
import { installDom } from './helpers/dom.mjs';

const read = (/** @type {string} */ l) => JSON.parse(readFileSync(new URL(`../i18n/${l}.json`, import.meta.url), 'utf8'));

/** @type {ReturnType<typeof installDom>} */
let dom;
beforeEach(() => { dom = installDom(); i18n.setDev(false); });
afterEach(() => { i18n.setLocale('en'); dom.restore(); });

/** An instance with small catalogues of its own, so a test does not depend on the shipped strings. */
const make = () => createI18n({ bundled: { en: { hi: 'Hello {name}', files: '{n, plural, one {# file} other {# files}}', kind: '{k, select, a {Alpha} other {Other}}', only: 'English only', apos: "Don't {x}", quote: "'{'x'}'", num: '{n, number} items' }, de: { hi: 'Hallo {name}' } } });

test('interpolation, apostrophes and quoted braces', () => {
  const x = make();
  assert.equal(x.t('hi', { name: 'Ada' }), 'Hello Ada');
  assert.equal(x.t('apos', { x: 'x' }), "Don't x");
  assert.equal(x.t('quote'), '{x}');
  assert.equal(x.t('num', { n: 1234567 }), '1,234,567 items');
});

test('select picks its case and falls to other', () => {
  const x = make();
  assert.equal(x.t('kind', { k: 'a' }), 'Alpha');
  assert.equal(x.t('kind', { k: 'zzz' }), 'Other');
});

test('English plural, with an exact case', () => {
  const x = createI18n({ bundled: { en: { f: '{n, plural, =0 {no files} one {# file} other {# files}}' } } });
  assert.deepEqual([0, 1, 2, 1000].map((n) => x.t('f', { n })), ['no files', '1 file', '2 files', '1,000 files']);
});

test('Russian plural categories one, few, many, other', () => {
  const x = createI18n({ bundled: { en: {}, ru: { f: '{n, plural, one {# файл} few {# файла} many {# файлов} other {# файла}}' } } });
  x.setLocale('ru');
  const out = Object.fromEntries([0, 1, 2, 4, 5, 11, 12, 21, 22, 25, 101, 111].map((n) => [n, x.t('f', { n }).replace(/\s/g, ' ')]));
  assert.deepEqual(out, { 0: '0 файлов', 1: '1 файл', 2: '2 файла', 4: '4 файла', 5: '5 файлов', 11: '11 файлов', 12: '12 файлов', 21: '21 файл', 22: '22 файла', 25: '25 файлов', 101: '101 файл', 111: '111 файлов' });
  assert.equal(x.t('f', { n: 1.5 }), '1,5 файла');
});

test('a missing key falls back to English per key, never shows a raw key in production', () => {
  const x = make();
  x.register('de', { hi: 'Hallo {name}' });
  x.setLocale('de');
  assert.equal(x.t('hi', { name: 'Ada' }), 'Hallo Ada');
  assert.equal(x.t('only'), 'English only');
  assert.equal(x.t('nope'), '');
  mock.method(console, 'warn', () => {});
  x.setDev(true);
  assert.equal(x.t('nope'), 'nope');
  mock.restoreAll();
});

test('a broken message falls back to English instead of failing the page', () => {
  const x = createI18n({ bundled: { en: { a: 'fine' } } });
  x.register('de', { a: '{oops' });
  x.setLocale('de');
  assert.equal(x.t('a'), 'fine');
});

test('a missing parameter renders empty', () => {
  assert.equal(make().t('hi', {}), 'Hello ');
});

test('register keeps only strings', () => {
  const x = createI18n({ bundled: { en: { a: 'A' } } });
  x.register('de', { a: 1, presets: [] });
  x.setLocale('de');
  assert.equal(x.t('a'), 'A');
});

test('syntax errors are reported as MessageSyntaxError', () => {
  for (const bad of ['{', '{n, plural, one {x}}', '{n, plural, few {x} other {y} few {z}}', '{n, plural, bogus {x} other {y}}', '{n, date}', 'x}', '{n, select, a {x}}', '{}']) assert.throws(() => parseMessage(bad), MessageSyntaxError, bad);
});

test('the locale follows the setting, then the browser', () => {
  assert.equal(detectLocale('de', ['ru']), 'de');
  assert.equal(detectLocale('system', ['fr-FR', 'ru-RU', 'de']), 'ru');
  assert.equal(detectLocale('system', ['fr-FR']), 'en');
  assert.equal(detectLocale('system', []), 'en');
  assert.equal(detectLocale('klingon', ['de']), 'de');
  assert.equal(detectLocale(PSEUDO, ['de']), 'de', 'pseudo is only for dev');
  assert.equal(detectLocale(PSEUDO, ['de'], true), PSEUDO);
});

test('setLocale updates <html lang> and tells the listeners once per change', () => {
  const x = createI18n({ bundled: { en: {}, de: {} } });
  let calls = 0;
  const off = x.onChange(() => calls++);
  x.setLocale('de');
  x.setLocale('de');
  assert.equal(document.documentElement.lang, 'de');
  assert.equal(calls, 1);
  x.setLocale('fr');
  assert.equal(x.locale(), 'en');
  assert.equal(document.documentElement.lang, 'en');
  off();
  x.setLocale('de');
  assert.equal(calls, 2);
});

test('pseudo-locale accents, pads and brackets, and only in dev', () => {
  i18n.setLocale(PSEUDO);
  assert.equal(i18n.locale(), 'en', 'refused outside dev');
  i18n.setDev(true);
  i18n.setLocale(PSEUDO);
  const out = t('time.today');
  assert.match(out, /^\[Ţöðáý~+\]$/);
  assert.equal(document.documentElement.lang, 'en-XA');
  assert.ok(languageChoices().some((c) => c.value === PSEUDO));
  i18n.setLocale('en');
  i18n.setDev(false);
  assert.ok(!languageChoices().some((c) => c.value === PSEUDO));
  assert.equal(languageChoices()[0].label, 'System default');
});

test('the shipped catalogues agree: keys, placeholders, plural categories', () => {
  assert.deepEqual(checkAll({ strict: true }), []);
  assert.deepEqual(readdirSync(new URL('../i18n/', import.meta.url)).sort(), ['de.json', 'en.json', 'ru.json']);
});

test('the check finds keys the code does not use and keys it asks for but lacks', () => {
  const english = read('en');
  assert.match(checkUsage({ ...english, 'zz.unused': 'x' }).join(), /zz\.unused: unused/);
  const { 'common.save': _gone, ...without } = english;
  assert.match(checkUsage(without).join(), /common\.save: used by t\(\) but not defined/);
});

test('a key missing in German or Russian falls back to English, and only the strict check calls it an error', () => {
  const { 'common.save': _gone, ...partial } = read('de');
  const catalogues = { en: read('en'), de: partial, ru: read('ru') };
  assert.deepEqual(checkAll({ strict: false, catalogues }), []);
  assert.deepEqual(checkAll({ strict: true, catalogues }), ['de/common.save: missing']);
});

test('the shipped catalogues pass the strict check, the one that `pnpm run check` runs', () => {
  assert.deepEqual(checkAll({ strict: true }), []);
});

test('the glossary pins terms, keeps product words and flags avoided words', () => {
  const glossary = { keep: ['Zaslon'], fixed: { 'chip.verdict.deny': { de: 'blockiert' } }, terms: [{ id: 'session', en: '\\bsessions?\\b', de: { use: ['Session'], avoid: ['Sitzung'] }, skip: ['x.'] }] };
  const run = (/** @type {string} */ key, /** @type {string} */ src, /** @type {string} */ en) => checkGlossary('de', key, src, en, glossary);
  assert.deepEqual(run('k', 'Alle Sessions', 'All sessions'), []);
  assert.match(run('k', 'Alle Sitzungen', 'All sessions').join(), /"session" is not written as Session/);
  assert.match(run('k', 'Session Sitzung', 'All sessions').join(), /must not be written as Sitzung/);
  assert.deepEqual(run('x.k', 'Alle Sitzungen', 'All sessions'), [], 'skipped prefix');
  assert.match(run('k', 'Ein Waechter', 'Zaslon guards').join(), /"Zaslon" must stay/);
  assert.match(run('chip.verdict.deny', 'verweigert', 'deny').join(), /pins "blockiert"/);
  assert.deepEqual(run('chip.verdict.deny', 'blockiert', 'deny'), []);
});

test('a text never starts with a space', () => {
  assert.match(checkMessage('de', 'k', ' zu', 'to').join(), /starts with a space/);
});

test('the check finds the mistakes translators make', () => {
  const en = '{n, plural, one {# file} other {# files}}';
  assert.match(checkMessage('ru', 'k', '{n, plural, one {# файл} other {# файла}}', en).join(), /lacks few, many/);
  assert.match(checkMessage('de', 'k', 'ohne {x}', 'with {n}').join(), /placeholders differ/);
  assert.match(checkMessage('de', 'k', '{n', en).join(), /expected/);
  assert.match(checkMessage('de', 'k', 'a — b', 'a').join(), /dash/);
  assert.match(checkMessage('de', 'k', '{k, select, a {x} other {y}}', '{k, select, b {x} other {y}}').join(), /other cases/);
  assert.deepEqual(checkMessage('de', 'k', '{n, plural, one {# Datei} other {# Dateien}}', en), []);
});

test('every locale file is valid JSON of plain strings', () => {
  for (const l of ['en', 'de', 'ru']) assert.ok(Object.values(read(l)).every((v) => typeof v === 'string'));
});

test('Russian never words dismiss as reject: a hidden card is "скрыть", a refused request is "отклонить"', () => {
  const read = (/** @type {string} */ l) => JSON.parse(readFileSync(new URL(`../i18n/${l}.json`, import.meta.url), 'utf8'));
  const [en, ru] = [read('en'), read('ru')];
  const dismissKeys = Object.keys(en).filter((k) => /\bdismiss(ed)?\b/i.test(en[k]));
  assert.ok(dismissKeys.length >= 5, 'the catalogue has dismiss texts to check');
  for (const k of dismissKeys) {
    assert.match(ru[k], /[Сс]крыт|[Сс]крыть/, `${k}: ${ru[k]}`);
    assert.doesNotMatch(ru[k], /[Оо]тклон/, `${k}: a dismissal reads like a denial`);
  }
});

test('the footer line and the subtitle of Settings stay short in every language, so neither wraps nor ends in dots', () => {
  for (const l of ['en', 'de', 'ru']) {
    const cat = JSON.parse(readFileSync(new URL(`../i18n/${l}.json`, import.meta.url), 'utf8'));
    assert.ok(cat['app.product'].replace('{version}', '0.4.2').length <= 28, `${l}: the product line fits the sidebar on one line`);
    assert.ok(cat['page.settings.hint'].length <= 60, `${l}: the Settings subtitle fits the title bar`);
  }
});
