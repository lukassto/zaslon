import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { adminContext, settle } from './helpers/admin.mjs';
import { fakeClock, installDom } from './helpers/dom.mjs';
import { render as settings } from '../pages/settings.js';
import { i18n } from '../lib/i18n.js';
import { TEST_FAILURES } from '../api/fake-notify.js';

/** @type {ReturnType<typeof installDom>} */ let dom;
/** @type {ReturnType<typeof fakeClock>} */ let clock;
beforeEach(() => {
  dom = installDom({ motion: 'off' });
  clock = fakeClock();
  for (const l of ['de', 'ru']) i18n.register(l, JSON.parse(readFileSync(new URL(`../i18n/${l}.json`, import.meta.url), 'utf8')));
});
afterEach(() => { i18n.setLocale('en'); clock.restore(); dom.restore(); });

const $ = (/** @type {ParentNode} */ root, /** @type {string} */ sel) => /** @type {HTMLElement} */ (root.querySelector(sel));
const $$ = (/** @type {ParentNode} */ root, /** @type {string} */ sel) => [...root.querySelectorAll(sel)].map((e) => /** @type {HTMLElement} */ (e));
const button = (/** @type {ParentNode} */ root, /** @type {string} */ label) => /** @type {HTMLButtonElement} */ ($$(root, 'button').find((b) => b.textContent?.trim().startsWith(label)));
const section = (/** @type {ParentNode} */ root, /** @type {string} */ title) => $$(root, '.z-formrow__section').find((s) => s.querySelector('h3')?.textContent?.startsWith(title)) ?? /** @type {HTMLElement} */ (/** @type {unknown} */ (null));
const rowOf = (/** @type {ParentNode} */ root, /** @type {string} */ label) => $$(root, '.z-formrow').find((r) => r.querySelector('.z-formrow__label b')?.textContent === label) ?? /** @type {HTMLElement} */ (/** @type {unknown} */ (null));
/** Types into a field the way a person does. */
function type(/** @type {HTMLElement} */ el, /** @type {string} */ value) {
  /** @type {HTMLInputElement} */ (el).value = value;
  el.dispatchEvent(new Event(el.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true }));
}

/** @param {any} ctx */
async function open(ctx) {
  const page = settings({ ...ctx, params: { tab: 'notify' } });
  document.body.appendChild(page.el);
  await settle();
  return page;
}

test('notifications: the tab shows the saved channels as references, the routes, the quiet hours and the limits', async () => {
  const page = await open(adminContext());
  assert.equal($(page.el, '.z-tabs__tab[aria-selected="true"]').textContent, 'Notifications');
  const titles = $$(page.el, '.z-formrow__section h3').map((h) => h.textContent);
  assert.deepEqual(titles, ['phone · ntfy', 'team · Slack webhook', 'Add a channel', 'Who gets what', 'Quiet hours', 'Limits']);
  const phone = section(page.el, 'phone');
  assert.equal($(rowOf(phone, 'Token'), 'select').value, 'keychain');
  assert.equal($(rowOf(phone, 'Token'), 'input').value, 'phone');
  assert.equal($(rowOf(phone, 'Server'), 'input').value, 'https://ntfy.example.org');
  assert.match(rowOf(phone, 'State').textContent ?? '', /Last message accepted 2 h ago/);
  assert.match(rowOf(section(page.el, 'team'), 'State').textContent ?? '', /Never tried/);
  assert.equal($(rowOf(section(page.el, 'team'), 'On'), '[role="switch"]').getAttribute('aria-checked'), 'false');
  assert.ok(!/secret|password/i.test(page.el.querySelector('input[type=password]')?.outerHTML ?? ''), 'no password field exists');
  assert.equal(page.el.querySelectorAll('input[type=password]').length, 0);
  page.destroy?.();
});

test('notifications: a change counts, the confirmation lists it by key path, the save writes the file and clears the bar', async () => {
  const ctx = adminContext();
  const page = await open(ctx);
  assert.equal($(page.el, '.z-savebar').getAttribute('aria-hidden'), 'true');
  const team = section(page.el, 'team');
  $(rowOf(team, 'On'), '[role="switch"]').click();
  type($(rowOf(section(page.el, 'Limits'), 'Rate limit per channel'), 'input'), '20');
  assert.equal($(page.el, '.z-savebar b').textContent, '2');
  button(page.el, 'Save').click();
  await settle();
  const lines = ctx.confirms[0].lines.join('\n');
  assert.match(lines, /channels\.team\.enabled: false to true/);
  assert.match(lines, /rate_limit\.max: 10 to 20/);
  assert.doesNotMatch(lines, /zaslon-7f3k|slack\.url/, 'no address or topic is shown, only the changed keys');
  const saved = await ctx.admin.notify();
  assert.equal(saved.channels[1].enabled, true);
  assert.equal(saved.rate_limit.max, 20);
  assert.equal(ctx.toasts.at(-1).message, 'Saved');
  assert.equal($(page.el, '.z-savebar').getAttribute('aria-hidden'), 'true');
  page.destroy?.();
});

test('notifications: a declined confirmation and a refused save keep the draft and the bar', async () => {
  const declined = adminContext({ confirm: false });
  let page = await open(declined);
  $(rowOf(section(page.el, 'team'), 'On'), '[role="switch"]').click();
  button(page.el, 'Save').click();
  await settle();
  assert.equal((await declined.admin.notify()).channels[1].enabled, false);
  assert.equal($(page.el, '.z-savebar b').textContent, '1');
  page.destroy?.();
  const failing = adminContext({ failSave: true });
  page = await open(failing);
  $(rowOf(section(page.el, 'team'), 'On'), '[role="switch"]').click();
  button(page.el, 'Save').click();
  await settle();
  assert.match(failing.toasts.at(-1).message, /^Not saved: notify\.yml changed on disk/);
  assert.equal(failing.toasts.at(-1).options.kind, 'warn');
  assert.equal($(page.el, '.z-savebar b').textContent, '1');
  page.destroy?.();
});

test('notifications: a channel that lacks a required field is caught before the server is asked, and the server refusal reaches the toast', async () => {
  const ctx = adminContext();
  const page = await open(ctx);
  type($(section(page.el, 'Add a channel'), 'input'), 'work');
  type($(section(page.el, 'Add a channel'), 'select'), 'slack');
  button(page.el, 'Add').click();
  assert.ok(section(page.el, 'work'));
  assert.match(rowOf(section(page.el, 'work'), 'State').textContent ?? '', /Not saved yet/);
  button(page.el, 'Save').click();
  await settle();
  assert.equal(ctx.confirms.length, 0);
  assert.match(ctx.toasts.at(-1).message, /work: Address is needed/);
  // A reference that the page cannot judge, such as a relative path, is refused by the server with its key path.
  const work = section(page.el, 'work');
  type($(rowOf(work, 'Address'), 'select'), 'file');
  type($(rowOf(work, 'Address'), 'input'), 'relative.url');
  button(page.el, 'Save').click();
  await settle();
  assert.match(ctx.toasts.at(-1).message, /^Not saved: notify\.yml: channels\.work\.url: the file must be an absolute path/);
  assert.equal(ctx.toasts.at(-1).message.includes('relative.url'), false, 'the value is not quoted');
  page.destroy?.();
});

test('notifications: routes, quiet hours and the minimum wait are edited and saved', async () => {
  const ctx = adminContext();
  const page = await open(ctx);
  const routes = section(page.el, 'Who gets what');
  const ask = rowOf(routes, 'A call waits for your decision');
  const [phoneBox, teamBox] = $$(ask, 'input[type=checkbox]');
  assert.equal(/** @type {HTMLInputElement} */ (phoneBox).checked, true);
  teamBox.click();
  type($(ask, 'select'), '300');
  const quiet = section(page.el, 'Quiet hours');
  type($$(quiet, 'input')[0], '23:30');
  button(page.el, 'Save').click();
  await settle();
  const saved = await ctx.admin.notify();
  assert.deepEqual(saved.routes[0].to, ['phone', 'team']);
  assert.equal(saved.routes[0].min_wait_seconds, 300);
  assert.equal(saved.quiet.from, '23:30');
  page.destroy?.();
});

test('notifications: bad quiet hours are caught before the server is asked', async () => {
  const ctx = adminContext();
  const page = await open(ctx);
  type($$(section(page.el, 'Quiet hours'), 'input')[0], '25:99');
  button(page.el, 'Save').click();
  await settle();
  assert.equal(ctx.confirms.length, 0);
  assert.match(ctx.toasts.at(-1).message, /HH:MM/);
  page.destroy?.();
});

test('notifications: removing a channel takes it out of the routes and the confirmation says so', async () => {
  const ctx = adminContext();
  const page = await open(ctx);
  button(section(page.el, 'team'), 'Remove').click();
  assert.equal(section(page.el, 'team'), null);
  button(page.el, 'Save').click();
  await settle();
  assert.match(ctx.confirms[0].lines.join('\n'), /channels\.team: slack to /);
  assert.deepEqual((await ctx.admin.notify()).channels.map((c) => c.name), ['phone']);
  page.destroy?.();
});

test('notifications: Send test works only for a saved, enabled, unchanged channel and asks first', async () => {
  const ctx = adminContext();
  const page = await open(ctx);
  assert.equal(button(section(page.el, 'team'), 'Send test').disabled, true, 'a channel that is off cannot be tested');
  assert.match(section(page.el, 'team').textContent ?? '', /turn the channel on to test it/);
  const phone = () => button(section(page.el, 'phone'), 'Send test');
  assert.equal(phone().disabled, false);
  type($(rowOf(section(page.el, 'phone'), 'Topic'), 'input'), 'other-topic');
  assert.equal(phone().disabled, true, 'an edit disables it until saved');
  button(page.el, 'Discard').click();
  assert.equal(phone().disabled, false);
  phone().click();
  await settle();
  assert.match(ctx.confirms.at(-1).lines.join(' '), /holds no command, path or secret/);
  assert.deepEqual(ctx.toasts.at(-1), { message: 'phone accepted the test message', options: { kind: 'ok' } });
  assert.match(rowOf(section(page.el, 'phone'), 'State').textContent ?? '', /accepted just now|s ago/);
  page.destroy?.();
});

test('notifications: a declined Send test sends nothing', async () => {
  const ctx = adminContext({ confirm: false });
  const page = await open(ctx);
  button(section(page.el, 'phone'), 'Send test').click();
  await settle();
  assert.equal(ctx.toasts.length, 0);
  assert.equal((await ctx.admin.notify()).state[0].last.at.length > 0, true);
  assert.match(rowOf(section(page.el, 'phone'), 'State').textContent ?? '', /2 h ago/, 'the old result stays');
  page.destroy?.();
});

test('notifications: every failure kind of a test is worded and an unrecoverable one shows the channel as paused', async () => {
  for (const kind of TEST_FAILURES) {
    const ctx = adminContext({ failTest: kind });
    const page = await open(ctx);
    button(section(page.el, 'phone'), 'Send test').click();
    await settle();
    const toast = ctx.toasts.at(-1);
    assert.match(toast.message, /^phone did not take the test message: [a-z]/, kind);
    assert.doesNotMatch(toast.message, new RegExp(`: ${kind}$`), `${kind} is worded, not shown as a code`);
    assert.equal(toast.options.kind, 'warn');
    const state = rowOf(section(page.el, 'phone'), 'State').textContent ?? '';
    assert.match(state, kind === 'forbidden' ? /Paused until a test succeeds/ : /Last try failed|Paused/);
    page.destroy?.();
  }
});

test('notifications: a refused test (not saved on the server) reaches the toast as an error', async () => {
  const ctx = adminContext();
  const page = await open(ctx);
  const real = ctx.admin.testNotify;
  ctx.admin.testNotify = async (n) => { await real('ghost'); return { ok: true, message: n }; };
  button(section(page.el, 'phone'), 'Send test').click();
  await settle();
  assert.match(ctx.toasts.at(-1).message, /^Test not sent: No such saved channel/);
  page.destroy?.();
});

test('notifications: the tab reads in German and Russian with no English leftovers and no raw keys', async () => {
  for (const [locale, words] of [['de', ['Benachrichtigungen', 'Test senden', 'Ruhezeiten', 'Wer bekommt was']], ['ru', ['Уведомления', 'Отправить проверку', 'Тихие часы', 'Кому что приходит']]]) {
    i18n.setLocale(locale);
    const ctx = adminContext();
    const page = await open(ctx);
    const text = page.el.textContent ?? '';
    assert.equal($(page.el, '.z-tabs__tab[aria-selected="true"]').textContent, words[0]);
    for (const w of words.slice(1)) assert.ok(text.includes(w), `${locale}: ${w}`);
    assert.doesNotMatch(text, /settings\.notify|\{[a-z]+\}/, `${locale}: raw key or placeholder`);
    assert.doesNotMatch(text, /Send test|Quiet hours|Who gets what/, `${locale}: English left`);
    page.destroy?.();
    i18n.setLocale('en');
  }
});

test('the fake and the HTTP client agree on the notification calls', async () => {
  const { createAdminHttpApi } = await import('../api/admin.js');
  /** @type {{ url: string, init: any }[]} */ const calls = [];
  const fetch = /** @type {any} */ (async (/** @type {string} */ url, /** @type {any} */ init) => { calls.push({ url, init }); return { ok: true, status: 200, json: async () => ({}) }; });
  const api = createAdminHttpApi({ fetch, csrf: () => 'tok' });
  await api.notify();
  await api.saveNotify({ channels: [] });
  await api.testNotify('phone');
  assert.deepEqual(calls.map((c) => `${c.init.method} ${c.url}`), ['GET /api/v1/notify', 'PUT /api/v1/notify', 'POST /api/v1/notify/test']);
  assert.deepEqual(JSON.parse(calls[2].init.body), { channel: 'phone', digest: false });
  await api.testNotify('phone', true);
  assert.deepEqual(JSON.parse(calls[3].init.body), { channel: 'phone', digest: true });
  assert.equal(calls[0].init.headers['X-Zaslon-CSRF'], 'tok');
  assert.equal(calls[1].init.headers['X-Zaslon-CSRF'], 'tok');
  const fake = (await import('../api/fake-admin.js')).createFakeAdminApi();
  const doc = await fake.notify();
  await assert.rejects(fake.saveNotify({ ...doc, base_hash: 'old' }), (e) => /** @type {any} */ (e).status === 409);
  await assert.rejects(fake.saveNotify({ ...doc, base_hash: doc.hash, routes: [{ ...doc.routes[0], to: ['ghost'] }, ...doc.routes.slice(1)] }), (e) => /** @type {any} */ (e).status === 400 && /routes\.ask_waiting\.to/.test(/** @type {any} */ (e).message));
  await assert.rejects(fake.testNotify('team'), (e) => /** @type {any} */ (e).status === 403);
  await assert.rejects(fake.testNotify('ghost'), (e) => /** @type {any} */ (e).status === 404);
  assert.deepEqual(await fake.testNotify('phone'), { ok: true, message: '' });
});

test('the min_wait setting is worded as a delay and says it does not cancel when the ask was answered', async () => {
  const { readFile } = await import('node:fs/promises');
  const cat = async (/** @type {string} */ l) => JSON.parse(await readFile(new URL(`../i18n/${l}.json`, import.meta.url), 'utf8'));
  const [en, de, ru] = await Promise.all([cat('en'), cat('de'), cat('ru')]);
  assert.match(en['settings.notify.min_wait.label'], /^Delay/);
  assert.match(de['settings.notify.min_wait.label'], /^Verzögerung/);
  assert.match(ru['settings.notify.min_wait.label'], /^Задержка/);
  for (const [lang, c] of [['en', en], ['de', de], ['ru', ru]]) {
    assert.doesNotMatch(c['settings.notify.min_wait.label'], /decision|Entscheidung|решени/i, `${lang}: the label must not promise to wait for a decision`);
  }
  assert.match(en['settings.notify.min_wait.hint'], /even if you answered/);
});

test('notifications: each channel has a digest switch with a day and an hour, off by default and shown only while on', async () => {
  const page = await open(adminContext());
  const phone = section(page.el, 'phone');
  assert.equal($(rowOf(phone, 'Weekly digest'), '[role="switch"]').getAttribute('aria-checked'), 'true');
  const when = rowOf(phone, 'Sent on');
  assert.equal(when.hidden, false);
  // The option that carries the selected attribute: the DOM of the test run reports a select value by index only for the first choices.
  const picked = $$(when, 'select').map((s) => { const o = /** @type {HTMLOptionElement} */ (s.querySelector('option[selected]')); return [o.value, o.textContent]; });
  assert.deepEqual(picked, [['mon', 'Monday'], ['8', '08:00']]);
  assert.match(rowOf(phone, 'Weekly digest').textContent ?? '', /no command, path or secret/);
  const team = section(page.el, 'team');
  assert.equal($(rowOf(team, 'Weekly digest'), '[role="switch"]').getAttribute('aria-checked'), 'false');
  assert.equal(rowOf(team, 'Sent on').hidden, true, 'no schedule while the digest is off');
  $(rowOf(team, 'Weekly digest'), '[role="switch"]').click();
  assert.equal(rowOf(team, 'Sent on').hidden, false);
  page.destroy?.();
});

test('notifications: the digest schedule is saved, listed by key path in the confirmation and kept by the file', async () => {
  const ctx = adminContext();
  const page = await open(ctx);
  const team = section(page.el, 'team');
  $(rowOf(team, 'Weekly digest'), '[role="switch"]').click();
  const [day, hour] = $$(rowOf(team, 'Sent on'), 'select');
  type(day, 'fri');
  type(hour, '17');
  assert.equal($(page.el, '.z-savebar b').textContent, '3');
  button(page.el, 'Save').click();
  await settle();
  const lines = ctx.confirms[0].lines.join('\n');
  assert.match(lines, /channels\.team\.digest\.enabled: false to true/);
  assert.match(lines, /channels\.team\.digest\.weekday: mon to fri/);
  assert.match(lines, /channels\.team\.digest\.hour: 8 to 17/);
  const saved = await ctx.admin.notify();
  assert.deepEqual(saved.channels[1].digest, { enabled: true, weekday: 'fri', hour: 17 });
  page.destroy?.();
});

test('notifications: Send digest now asks first, goes through the saved channel and words the answer', async () => {
  const ctx = adminContext();
  /** @type {any[]} */ const calls = [];
  const real = ctx.admin.testNotify;
  ctx.admin.testNotify = async (n, d) => { calls.push([n, d]); return real(n, d); };
  const page = await open(ctx);
  assert.equal(button(section(page.el, 'team'), 'Send digest now').disabled, true, 'a channel that is off cannot send');
  button(section(page.el, 'phone'), 'Send digest now').click();
  await settle();
  assert.match(ctx.confirms[0].title, /Send the digest through phone now/);
  assert.match(ctx.confirms[0].lines.join(' '), /no command, path or secret/);
  assert.deepEqual(calls, [['phone', true]]);
  assert.equal(ctx.toasts.at(-1).message, 'phone accepted the digest');
  page.destroy?.();
  const declined = adminContext({ confirm: false });
  const again = await open(declined);
  button(section(again.el, 'phone'), 'Send digest now').click();
  await settle();
  assert.equal(declined.toasts.length, 0, 'nothing was sent after a declined confirmation');
  again.destroy?.();
});

test('notifications: a failed digest send is worded, not shown as a code', async () => {
  const ctx = adminContext({ failTest: 'forbidden' });
  const page = await open(ctx);
  button(section(page.el, 'phone'), 'Send digest now').click();
  await settle();
  assert.match(ctx.toasts.at(-1).message, /^phone did not take the digest: the credential is wrong/);
  assert.equal(ctx.toasts.at(-1).options.kind, 'warn');
  page.destroy?.();
});

test('notifications: the digest reads in German and Russian, and the quiet hours can allow it', async () => {
  for (const [locale, words] of [['de', ['Wöchentliche Zusammenfassung', 'Montag', 'Zusammenfassung jetzt senden']], ['ru', ['Недельная сводка', 'Понедельник', 'Отправить сводку сейчас']]]) {
    i18n.setLocale(locale);
    const page = await open(adminContext());
    const text = page.el.textContent ?? '';
    for (const w of words) assert.ok(text.includes(w), `${locale}: ${w}`);
    assert.doesNotMatch(text, /settings\.notify|Weekly digest|Send digest now/, `${locale}: raw key or English left`);
    page.destroy?.();
    i18n.setLocale('en');
  }
  const page = await open(adminContext());
  assert.ok($$(section(page.el, 'Quiet hours'), 'label').some((l) => l.textContent?.includes('The weekly digest')));
  page.destroy?.();
});

test('the fake refuses a digest day or hour that the guard would refuse', async () => {
  const fake = (await import('../api/fake-admin.js')).createFakeAdminApi();
  const doc = await fake.notify();
  for (const [digest, path] of [[{ enabled: true, weekday: 'funday', hour: 8 }, 'weekday'], [{ enabled: true, weekday: 'mon', hour: 24 }, 'hour']]) {
    const channels = [{ ...doc.channels[0], digest }, ...doc.channels.slice(1)];
    await assert.rejects(fake.saveNotify({ ...doc, channels, base_hash: doc.hash }), (e) => /** @type {any} */ (e).status === 400 && new RegExp(`channels\\.phone\\.digest\\.${path}`).test(/** @type {any} */ (e).message));
  }
});
