import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { adminContext, settle } from './helpers/admin.mjs';
import { flush, makeContext } from './helpers/app.mjs';
import { fakeClock, installDom } from './helpers/dom.mjs';
import { render as health } from '../pages/health.js';
import { render as rules } from '../pages/rules.js';
import { render as search } from '../pages/search.js';
import { lifetime } from '../pages/kit.js';
import { i18n } from '../lib/i18n.js';

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => {
  dom = installDom({ motion: 'off' });
  clock = fakeClock();
  for (const l of ['de', 'ru']) i18n.register(l, JSON.parse(readFileSync(new URL(`../i18n/${l}.json`, import.meta.url), 'utf8')));
});
afterEach(() => { i18n.setLocale('en'); clock.restore(); dom.restore(); });

test('a lifetime reads right in the plural forms of each language', () => {
  const days = (/** @type {number} */ n) => lifetime(n * 86400);
  assert.equal(days(1), '1 day');
  assert.equal(days(3), '3 days');
  i18n.setLocale('de');
  assert.deepEqual([1, 3].map(days), ['1 Tag', '3 Tage']);
  i18n.setLocale('ru');
  assert.deepEqual([1, 2, 5, 11, 21, 22, 25].map(days), ['1 день', '2 дня', '5 дней', '11 дней', '21 день', '22 дня', '25 дней']);
  assert.equal(lifetime(4 * 3600), '4 ч');
});

test('Search: a chip in any language runs the English query the server understands', async () => {
  i18n.setLocale('de');
  const el = /** @type {HTMLElement} */ (search(makeContext()).el);
  document.body.appendChild(el);
  await flush();
  const chip = [...el.querySelectorAll('.z-empty .z-button')].find((b) => b.textContent === 'Kubernetes-Secrets');
  assert.ok(chip, 'the chip is German');
  /** @type {HTMLElement} */ (chip).click();
  await flush();
  assert.equal(/** @type {HTMLInputElement} */ (el.querySelector('input')).value, 'kubernetes secrets');
  assert.ok(el.querySelector('.z-searchgroup'), 'the English query finds rules');
});

test('Health: the index state is shown through its label', async () => {
  i18n.setLocale('de');
  const page = health(adminContext());
  document.body.appendChild(page.el);
  await settle();
  assert.match(page.el.textContent ?? '', /Suchindex/);
  assert.match(page.el.textContent ?? '', /veraltet/);
  assert.doesNotMatch(page.el.textContent ?? '', /\bstale\b/);
  page.destroy?.();
});

test('Health: the doctor checks are worded in the language of the page and fall back to English', async () => {
  const shown = async (/** @type {string} */ locale) => {
    i18n.setLocale(locale);
    const page = health(adminContext());
    document.body.appendChild(page.el);
    await settle();
    const text = page.el.textContent ?? '';
    page.destroy?.();
    page.el.remove();
    return text;
  };
  assert.match(await shown('de'), /host\.hook\.pre/);
  assert.match(await shown('de'), /Es ist kein Zaslon-Hook registriert/);
  assert.match(await shown('ru'), /Hook Zaslon не зарегистрирован/);
  const en = await shown('en');
  assert.match(en, /no Zaslon hook is registered/);
  assert.doesNotMatch(en, /kein Zaslon-Hook/);
});

test('Rules: a number set in its own element still counts the noun in Russian', async () => {
  i18n.setLocale('ru');
  const page = rules(adminContext());
  document.body.appendChild(page.el);
  await settle();
  assert.match(page.el.textContent ?? '', /\d+ срабатыва\S+ за 30 дней/);
  page.destroy?.();
});
