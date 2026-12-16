import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { adminContext, settle } from './helpers/admin.mjs';
import { fakeClock, installDom } from './helpers/dom.mjs';
import { render as rules } from '../pages/rules.js';
import { i18n } from '../lib/i18n.js';

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => {
  dom = installDom({ motion: 'off' });
  clock = fakeClock();
  for (const l of ['de', 'ru']) i18n.register(l, JSON.parse(readFileSync(new URL(`../i18n/${l}.json`, import.meta.url), 'utf8')));
});
afterEach(() => { i18n.setLocale('en'); clock.restore(); dom.restore(); });

const RULE = 'git.reset-hard';
const WORDS = /** @type {const} */ ({ en: /Discards uncommitted work/, de: /Verwirft Änderungen/, ru: /Отбрасывает незакоммиченные/ });

/** Mounts the Rules page with one rule selected; the detail text is what the server sent for the reader's language. */
async function open(/** @type {any} */ ctx) {
  const page = rules({ ...ctx, params: { rule: RULE } });
  document.body.appendChild(page.el);
  await settle();
  return page;
}

for (const lang of /** @type {const} */ (['en', 'de', 'ru'])) {
  test(`the rule detail shows the description the server worded in ${lang}`, async () => {
    i18n.setLocale(lang);
    const page = await open(adminContext());
    assert.match(page.el.textContent ?? '', WORDS[lang]);
    // The rule as written is the YAML of the policy pack and stays as it is.
    assert.match(page.el.textContent ?? '', /id: git\.reset-hard/);
  });
}

test('a rule the server has not translated shows its English description in German and Russian', async () => {
  for (const lang of /** @type {const} */ (['de', 'ru'])) {
    i18n.setLocale(lang);
    const ctx = adminContext();
    const detail = ctx.admin.ruleDetail.bind(ctx.admin);
    ctx.admin.ruleDetail = async (/** @type {string} */ id) => {
      const d = await detail(id);
      return { ...d, reason: 'Discards uncommitted work.', rule: { ...d.rule, summary: 'Discards uncommitted work.' } };
    };
    const page = await open(ctx);
    assert.match(page.el.textContent ?? '', WORDS.en, lang);
    page.destroy?.();
    document.body.replaceChildren();
  }
});

test('while the detail loads or when it fails, the summary of the list is the description', async () => {
  i18n.setLocale('ru');
  const ctx = adminContext();
  ctx.admin.ruleDetail = async () => { throw new Error('offline'); };
  const page = await open(ctx);
  assert.match(page.el.textContent ?? '', WORDS.ru);
});

test('a rule of the user keeps its own description in every language', async () => {
  i18n.setLocale('de');
  const ctx = adminContext();
  const page = rules({ ...ctx, params: { rule: 'user.make-test' } });
  document.body.appendChild(page.el);
  await settle();
  assert.match(page.el.textContent ?? '', /My make targets are safe\./);
});

test('the golden examples of every fake rule are commands the rule really matches and really leaves alone', async () => {
  const { RULES, EXAMPLES, evaluate } = await import('../api/fake-rules.js');
  for (const r of RULES) {
    const ex = /** @type {any} */ (EXAMPLES)[r.id];
    assert.ok(ex && ex.match.length > 0 && ex.notMatch.length > 0, `${r.id}: one match and one not_match example`);
    for (const c of ex.match) assert.ok(evaluate(c).hits.some((h) => h.id === r.id), `${r.id} must match ${c}`);
    for (const c of ex.notMatch) assert.ok(!evaluate(c).hits.some((h) => h.id === r.id), `${r.id} must not match ${c}`);
    for (const c of [...ex.match, ...ex.notMatch]) assert.doesNotMatch(c, /^[\w-]+ example$/, `${r.id}: a real command, not a placeholder`);
  }
});
