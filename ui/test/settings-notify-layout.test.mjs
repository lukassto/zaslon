import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { adminContext, settle } from './helpers/admin.mjs';
import { fakeClock, installDom } from './helpers/dom.mjs';
import { $, $$, button, open, rowOf, section, type, unfolded } from './helpers/notify.mjs';
import { i18n } from '../lib/i18n.js';

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => {
  dom = installDom({ motion: 'off' });
  clock = fakeClock();
  for (const l of ['de', 'ru']) i18n.register(l, JSON.parse(readFileSync(new URL(`../i18n/${l}.json`, import.meta.url), 'utf8')));
});
afterEach(() => { i18n.setLocale('en'); clock.restore(); dom.restore(); });

test('notifications: a channel that is off folds into one compact row that opens on a click and stays open', async () => {
  const page = await open(adminContext());
  const folded = section(page.el, 'Channels that are off');
  assert.equal(section(page.el, 'team'), null, 'no full section for a channel that is off');
  const row = rowOf(folded, 'team · Slack webhook');
  assert.match(row.textContent ?? '', /Never tried/);
  assert.equal($(row, '.z-tag').textContent, 'Off');
  button(row, 'Show settings').click();
  assert.ok(section(page.el, 'team'), 'the full section is there after the click');
  assert.equal(section(page.el, 'Channels that are off'), null, 'nothing is left to fold');
  // Another rebuild keeps it open.
  type($(section(page.el, 'Add a channel'), 'input'), 'work');
  button(page.el, 'Add').click();
  assert.ok(section(page.el, 'team') && section(page.el, 'work'));
  page.destroy?.();
});

test('notifications: a folded channel with unsaved edits stays open through a rebuild', async () => {
  const page = await open(adminContext());
  const team = unfolded(page.el, 'team');
  type($(rowOf(team, 'Address'), 'input'), '~/.config/zaslon/other.url');
  type($(section(page.el, 'Add a channel'), 'input'), 'work');
  button(page.el, 'Add').click();
  assert.ok(section(page.el, 'team'), 'the edited channel is still open');
  page.destroy?.();
});

test('notifications: Remove, Add, Send test and Send digest now all carry the lock while changes are off, and Remove needs the check', async () => {
  const ctx = adminContext({ armed: false });
  const page = await open(ctx);
  const phone = section(page.el, 'phone');
  for (const label of ['Send test', 'Send digest now', 'Remove']) assert.ok(button(phone, label).hasAttribute('data-write'), label);
  assert.ok(button(section(page.el, 'Add a channel'), 'Add').hasAttribute('data-write'));
  button(phone, 'Remove').click();
  assert.ok(section(page.el, 'phone'), 'nothing is taken out while changes are off');
  assert.equal($(page.el, '.z-savebar').getAttribute('aria-hidden'), 'true');
  page.destroy?.();
});

test('notifications: Remove takes the channel out of the draft and its routes, and Undo puts both back where they were', async () => {
  const ctx = adminContext();
  const page = await open(ctx);
  button(section(page.el, 'phone'), 'Remove').click();
  assert.equal(section(page.el, 'phone'), null);
  assert.match(ctx.toasts.at(-1).message, /^Channel phone removed\./);
  assert.equal(typeof ctx.toasts.at(-1).options.undo, 'function');
  assert.notEqual($(page.el, '.z-savebar').getAttribute('aria-hidden'), 'true', 'the change is counted');
  ctx.toasts.at(-1).options.undo();
  assert.deepEqual($$(page.el, '.z-formrow__section h3').map((h) => h.textContent).slice(0, 2), ['phone · ntfy', 'Channels that are off']);
  const ask = rowOf(section(page.el, 'Who gets what'), 'A call waits for your decision');
  assert.equal($$(ask, 'input[type=checkbox]').map((c) => /** @type {HTMLInputElement} */ (c).checked).join(), 'true,false', 'back in the route');
  assert.equal($(page.el, '.z-savebar').getAttribute('aria-hidden'), 'true', 'nothing is left to save');
  page.destroy?.();
});

test('notifications: the ntfy topic is hidden until Show, never shown in the confirmation and never in a toast', async () => {
  const ctx = adminContext();
  const page = await open(ctx);
  const phone = section(page.el, 'phone');
  const topic = /** @type {HTMLInputElement} */ ($(rowOf(phone, 'Topic'), 'input'));
  assert.equal(topic.type, 'password');
  button(rowOf(phone, 'Topic'), 'Show').click();
  assert.equal(topic.type, 'text');
  button(rowOf(phone, 'Topic'), 'Hide').click();
  assert.equal(topic.type, 'password');
  type(topic, 'a-new-long-random-topic');
  button(page.el, 'Save').click();
  await settle();
  const text = ctx.confirms[0].lines.join('\n');
  assert.match(text, /channels\.phone\.topic/);
  assert.doesNotMatch(text, /zaslon-7f3k|a-new-long-random-topic/);
  assert.ok(ctx.toasts.every((x) => !/zaslon-7f3k|a-new-long-random-topic/.test(x.message)));
  page.destroy?.();
});

test('notifications: the delay and the digest schedule read as sentences in every language, with the right plural forms', async () => {
  const expected = {
    en: { wait: ['Send at once', 'Send after 30 seconds', 'Send after 1 minute', 'Send after 2 minutes', 'Send after 30 minutes', 'Send after 1 hour'], days: ['Every Monday', 'Every Sunday'], hour: 'at 08:00' },
    de: { wait: ['Sofort senden', 'Senden nach 30 Sekunden', 'Senden nach 1 Minute', 'Senden nach 2 Minuten', 'Senden nach 30 Minuten', 'Senden nach 1 Stunde'], days: ['Jeden Montag', 'Jeden Sonntag'], hour: 'um 08:00' },
    ru: { wait: ['Отправить сразу', 'Отправить через 30 секунд', 'Отправить через 1 минуту', 'Отправить через 2 минуты', 'Отправить через 5 минут', 'Отправить через 30 минут', 'Отправить через 1 час'], days: ['Каждый понедельник', 'Каждую пятницу', 'Каждое воскресенье'], hour: 'в 08:00' },
  };
  for (const [locale, want] of Object.entries(expected)) {
    i18n.setLocale(locale);
    const page = await open(adminContext());
    const lists = $$(page.el, 'select').map((s) => $$(s, 'option').map((o) => o.textContent));
    assert.ok(lists.some((o) => want.wait.every((w) => o.includes(w))), `${locale}: the delay select`);
    assert.ok(lists.some((o) => want.days.every((d) => o.includes(d))), `${locale}: the day select`);
    assert.ok(lists.some((o) => o.includes(want.hour)), `${locale}: ${want.hour}`);
    page.destroy?.();
    i18n.setLocale('en');
  }
});
