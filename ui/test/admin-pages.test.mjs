import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { adminContext, settle } from './helpers/admin.mjs';
import { fakeClock, installDom } from './helpers/dom.mjs';
import { render as approvals } from '../pages/approvals.js';
import { render as health } from '../pages/health.js';
import { render as learn } from '../pages/learn.js';
import { render as query, draftFromRows } from '../pages/query.js';
import { render as rules } from '../pages/rules.js';
import { render as settings } from '../pages/settings.js';
import { PAGES } from '../app/registry.js';

const ADMIN_IDS = Object.freeze(['approvals', 'learn', 'query', 'rules', 'health', 'settings']);

/** @type {ReturnType<typeof installDom>} */
let dom;
/** @type {ReturnType<typeof fakeClock>} */
let clock;
beforeEach(() => { dom = installDom({ motion: 'off' }); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

const $ = (/** @type {ParentNode} */ root, /** @type {string} */ sel) => /** @type {HTMLElement} */ (root.querySelector(sel));
const $$ = (/** @type {ParentNode} */ root, /** @type {string} */ sel) => [...root.querySelectorAll(sel)].map((e) => /** @type {HTMLElement} */ (e));
const button = (/** @type {ParentNode} */ root, /** @type {string} */ label) => /** @type {HTMLButtonElement} */ ($$(root, 'button').find((b) => b.textContent?.trim().startsWith(label)));
/** Mounts a page into the document and lets its first loads settle. */
async function open(/** @type {(ctx: any) => { el: HTMLElement, destroy?: () => void }} */ mount, /** @type {any} */ ctx) {
  const page = mount(ctx);
  document.body.appendChild(page.el);
  await settle();
  return page;
}

test('every admin page is in the shell registry with a title, a hint and a page module that renders', async () => {
  for (const id of ADMIN_IDS) {
    const p = PAGES.find((x) => x.id === id);
    assert.ok(p?.title && p.hint && p.load, `${id} is wired`);
    assert.equal(typeof (await p.load()).render, 'function');
  }
});

test('approvals: releases, typed approvals and history are listed on their tabs; the rings run', async () => {
  for (const [tab, probe] of [['releases', '.z-approvalrow'], ['typed', '.z-approvalrow'], ['history', '.z-historyrow']]) {
    const ctx = adminContext({ params: { tab } });
    const page = await open(approvals, ctx);
    assert.ok($$(page.el, probe).length >= 1, `${tab} lists rows`);
    assert.ok(tab === 'history' ? /Expired and revoked/.test(ctx.headers.at(-1).sub) : $$(page.el, '.z-ring').length >= 1, `${tab} runs rings`);
    page.destroy?.();
  }
});

test('approvals: revoke leaves at once, undo cancels it, and the request goes out after the undo window', async () => {
  const ctx = adminContext({ params: { tab: 'releases' } });
  const page = await open(approvals, ctx);
  const rows = () => $$(page.el, '.z-approvalrow:not([data-state~="leaving"])').length;
  const before = rows();
  const total = (await ctx.admin.approvals()).items.length;
  button($(page.el, '.z-approvalrow'), 'Revoke').click();
  assert.equal(rows(), before - 1);
  const undo = ctx.toasts.at(-1).options.undo;
  assert.equal(typeof undo, 'function');
  undo();
  await settle();
  assert.equal(rows(), before, 'undo brings the row back');
  button($(page.el, '.z-approvalrow'), 'Revoke').click();
  clock.tick(10000);
  await settle();
  assert.equal(rows(), before - 1);
  assert.equal((await ctx.admin.approvals()).items.length, total - 1, 'the server revoked it');
  page.destroy?.();
});

test('approvals: while changes are off nothing is revoked', async () => {
  const ctx = adminContext({ armed: false, params: { tab: 'releases' } });
  const page = await open(approvals, ctx);
  const before = (await ctx.admin.approvals()).items.length;
  button($(page.el, '.z-approvalrow'), 'Revoke').click();
  clock.tick(20000);
  await settle();
  assert.equal((await ctx.admin.approvals()).items.length, before);
  page.destroy?.();
});

test('approvals: a new release needs the form, then the confirmation with presence', async () => {
  const ctx = adminContext({ params: { tab: 'releases' } });
  const page = await open(approvals, ctx);
  const before = (await ctx.admin.approvals()).items.length;
  /** @type {HTMLElement} */ (ctx.headers.at(-1).primary).click();
  clock.tick(1500);
  const dialog = $(document, 'dialog');
  assert.ok(dialog);
  button(dialog, 'Review and create').click();
  await settle();
  assert.equal(ctx.confirms.length, 1);
  assert.match(ctx.confirms[0].title, /directory/);
  assert.equal((await ctx.admin.approvals()).items.length, before + 1);
  assert.match(ctx.toasts.at(-1).message, /Release created/);
  page.destroy?.();
});

test('approvals: a cancelled confirmation creates nothing', async () => {
  const ctx = adminContext({ confirm: false, params: { tab: 'releases' } });
  const page = await open(approvals, ctx);
  const before = (await ctx.admin.approvals()).items.length;
  /** @type {HTMLElement} */ (ctx.headers.at(-1).primary).click();
  clock.tick(1500);
  button($(document, 'dialog'), 'Review and create').click();
  await settle();
  assert.equal((await ctx.admin.approvals()).items.length, before);
  page.destroy?.();
});

test('learn: one card at a time with the case below; approving sends after the undo window', async () => {
  const ctx = adminContext();
  const page = await open(learn, ctx);
  assert.equal($$(page.el, '.z-needcard[data-id="ln-1"]').length, 1);
  assert.match(page.el.textContent ?? '', /What would be created/);
  assert.match(page.el.textContent ?? '', /Probation will watch/);
  assert.ok($$(page.el, '.z-datagrid tbody tr').length > 0, 'the evidence table');
  assert.match(page.el.textContent ?? '', /Held back/);
  clock.tick(600);
  button($(page.el, '.z-needcard[data-id="ln-1"]'), 'Approve').click();
  await settle();
  assert.equal(ctx.confirms.length, 1);
  clock.tick(10000);
  await settle();
  const state = await ctx.admin.learn();
  assert.ok(state.approvals.some((/** @type {any} */ a) => a.suggestion === 'ln-1'));
  page.destroy?.();
});

test('learn: dismiss is sent as a dismissal and the suggestion leaves the list', async () => {
  const ctx = adminContext();
  const page = await open(learn, ctx);
  button($(page.el, '.z-needcard[data-id="ln-1"]'), 'Dismiss').click();
  clock.tick(10000);
  await settle();
  const state = await ctx.admin.learn();
  assert.ok(!state.suggestions.some((/** @type {any} */ s) => s.id === 'ln-1'));
  assert.equal(state.dismissed.length, 1);
  page.destroy?.();
});

test('rules: validation is live, errors reach the gutter, a good draft passes', async () => {
  const ctx = adminContext();
  const page = await open(rules, ctx);
  clock.tick(300);
  await settle();
  assert.match(page.el.textContent ?? '', /Valid\./);
  const area = /** @type {HTMLTextAreaElement} */ ($(page.el, '.z-editor__text'));
  area.value = 'version: 1\nrules:\n  - id: Bad\n    verdict: ask\n';
  area.dispatchEvent(new window.Event('input', { bubbles: true }));
  clock.tick(300);
  await settle();
  assert.match(page.el.textContent ?? '', /cannot save/);
  assert.ok($$(page.el, '.z-editor__line[data-state~="err"]').length >= 1);
  page.destroy?.();
});

test('rules: the form edits the same text as the YAML', async () => {
  const ctx = adminContext();
  const page = await open(rules, ctx);
  button(page.el, 'Form').click();
  await settle();
  const reason = /** @type {HTMLInputElement} */ ($$(page.el, 'input').find((i) => i.getAttribute('aria-label') === 'Reason'));
  reason.value = 'changed from the form';
  reason.dispatchEvent(new window.Event('input', { bubbles: true }));
  assert.match(/** @type {HTMLTextAreaElement} */ ($(page.el, '.z-editor__text')).value, /changed from the form/);
  page.destroy?.();
});

test('rules: save asks for the confirmation with presence, writes and keeps the new hash', async () => {
  const ctx = adminContext();
  const page = await open(rules, ctx);
  clock.tick(300);
  await settle();
  const area = /** @type {HTMLTextAreaElement} */ ($(page.el, '.z-editor__text'));
  area.value = area.value.replace('terraform apply changes real infrastructure.', 'terraform apply changes things.');
  area.dispatchEvent(new window.Event('input', { bubbles: true }));
  clock.tick(300);
  await settle();
  button(page.el, 'Save policy').click();
  await settle();
  assert.equal(ctx.confirms.length, 1);
  assert.match((await ctx.admin.policy()).text, /changes things/);
  assert.match(ctx.toasts.at(-1).message, /Saved\. Previous version kept as policy-versions/);
  page.destroy?.();
});

test('rules: a save the server refuses is reported and the draft stays', async () => {
  const ctx = adminContext({ failSave: true });
  const page = await open(rules, ctx);
  clock.tick(300);
  await settle();
  button(page.el, 'Save policy').click();
  await settle();
  assert.match(ctx.toasts.at(-1).message, /Not saved/);
  page.destroy?.();
});

test('rules: try shows the verdict, replay lists what changes, the agent panel says drafts only', async () => {
  const ctx = adminContext();
  const page = await open(rules, ctx);
  const input = /** @type {HTMLTextAreaElement} */ ($$(page.el, 'textarea').find((t) => t.getAttribute('aria-label') === 'Try a command'));
  input.value = 'terraform apply';
  input.dispatchEvent(new window.Event('input', { bubbles: true }));
  await settle();
  assert.match(page.el.textContent ?? '', /Verdict/);
  button(page.el, 'Replay last 14 days').click();
  await settle();
  assert.match(page.el.textContent ?? '', /past calls would change/);
  assert.match(page.el.textContent ?? '', /Drafts only\. An agent never saves a rule\./);
  page.destroy?.();
});

test('rules: a drafted rule loads into the editor and is not saved', async () => {
  const ctx = adminContext();
  const page = await open(rules, ctx);
  const description = /** @type {HTMLTextAreaElement} */ ($$(page.el, 'textarea').find((t) => t.getAttribute('aria-label') === 'Describe the rule'));
  description.value = 'Ask me before `kubectl delete`';
  button(page.el, 'Draft').click();
  await settle();
  button(page.el, 'Load into editor').click();
  assert.match(/** @type {HTMLTextAreaElement} */ ($(page.el, '.z-editor__text')).value, /user\.ask-kubectl-delete/);
  assert.doesNotMatch((await ctx.admin.policy()).text, /kubectl/);
  page.destroy?.();
});

test('query: the first example runs, Cmd+Enter runs again, errors show, the badge says read-only', async () => {
  const ctx = adminContext();
  const page = await open(query, ctx);
  assert.match(page.el.textContent ?? '', /read-only, index rebuilt/);
  assert.match(page.el.textContent ?? '', /max 1000 rows, 2 s limit/);
  assert.ok($$(page.el, '.z-datagrid tbody tr').length > 0);
  const area = /** @type {HTMLTextAreaElement} */ ($(page.el, '.z-editor__text'));
  area.value = 'SELECT nope FROM calls';
  area.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Enter', metaKey: true, bubbles: true }));
  await settle();
  assert.match(page.el.textContent ?? '', /Unknown column "nope"/);
  page.destroy?.();
});

test('query: suggestions appear while typing and Tab takes one', async () => {
  const ctx = adminContext();
  const page = await open(query, ctx);
  const area = /** @type {HTMLTextAreaElement} */ ($(page.el, '.z-editor__text'));
  area.value = 'SELECT ver';
  area.selectionStart = area.selectionEnd = area.value.length;
  area.dispatchEvent(new window.Event('input', { bubbles: true }));
  assert.ok($$(page.el, '.z-editor__option').some((o) => o.textContent?.startsWith('verdict')));
  area.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true }));
  assert.match(area.value, /SELECT verdict/);
  page.destroy?.();
});

test('query: save, reuse and delete a query; export CSV is a download; the draft goes to Rules', async () => {
  const ctx = adminContext();
  const page = await open(query, ctx);
  button(page.el, 'Save query').click();
  assert.equal(JSON.parse(ctx.storage.get('query.saved')).length, 1);
  button(page.el, 'delete').click();
  assert.equal(JSON.parse(ctx.storage.get('query.saved')).length, 0);
  button(page.el, 'Export CSV').click();
  assert.equal(ctx.downloads[0].name, 'zaslon-query.csv');
  assert.match(ctx.downloads[0].text, /^rule,asks\n/);
  page.destroy?.();
  const rows = [{ shape: 'git push --force origin a', base_verdict: 'ask' }, { shape: 'git push --force origin b', base_verdict: 'ask' }];
  const text = /** @type {string} */ (draftFromRows(rows));
  assert.match(text, /commands: \[git\]/);
  assert.match(text, /words: \[push\]/);
  assert.match(text, /verdict: allow/);
  assert.equal(draftFromRows([{ rule: 'x' }]), null);
});

test('health: doctor results carry their fix command, latency shows, the log can be filtered', async () => {
  const ctx = adminContext();
  const page = await open(health, ctx);
  assert.ok($$(page.el, '.z-checkrow').length >= 5);
  assert.ok($$(page.el, '.z-checkrow .z-cli').length >= 1);
  for (const cli of $$(page.el, '.z-checkrow .z-cli')) assert.match(cli.textContent ?? '', /zaslon [a-z ]+$/, 'the box holds a command');
  for (const cli of $$(page.el, '.z-checkrow .z-cli')) assert.doesNotMatch(cli.textContent ?? '', /`|Run /, 'no sentence in the box');
  assert.ok($$(page.el, '.z-checkrow__detail').some((d) => d.textContent === 'Run zaslon init.'), 'the sentence stands outside the box');
  assert.match(page.el.textContent ?? '', /Hook p95/);
  const lines = () => $$(page.el, '.z-logview__line').length;
  const all = lines();
  assert.ok(all > 0);
  button(page.el, 'info').click();
  assert.ok(lines() < all, 'the info level is switched off');
  page.destroy?.();
});

test('settings: seven tabs without numbers, the theme tab is the one from the route', async () => {
  const ctx = adminContext({ params: { tab: 'theme' } });
  const page = await open(settings, ctx);
  assert.deepEqual($$(page.el, '.z-tabs__tab').map((t) => t.textContent), ['General', 'Theme', 'Approvals', 'Notifications', 'Security', 'Data and logs', 'About']);
  assert.equal($(page.el, '.z-tabs__tab[aria-selected="true"]').textContent, 'Theme');
  assert.equal($$(page.el, '.z-presettile').length, 3);
  page.destroy?.();
});

test('settings about: four cards, the version of the footer, external links that open safely and a link to Health', async () => {
  const ctx = adminContext({ params: { tab: 'about' } });
  const page = await open(settings, ctx);
  assert.deepEqual($$(page.el, '.z-card__header h2').map((h) => h.textContent), ['Product', 'Network', 'Trust', 'Credits and links']);
  assert.ok($(page.el, '.z-card h3').textContent.endsWith((await ctx.admin.health()).version), 'one version for the footer and the tab');
  const external = $$(page.el, 'a[target="_blank"]');
  assert.equal(external.length, 7, 'four links of the credits card and one proof link for each of three network claims');
  assert.ok(external.every((a) => a.getAttribute('rel') === 'noopener noreferrer' && a.getAttribute('href').startsWith('https://github.com/')));
  const proofs = external.filter((a) => a.textContent === 'How this is checked');
  assert.ok(proofs.length === 3 && proofs.every((a) => a.getAttribute('href').endsWith('/docs/explanation/architecture.md#the-network-precisely')), 'the hook, the dashboard and the telemetry claim each link to where they are checked');
  assert.equal($(page.el, 'a[href="#/health"]').textContent, 'Open Health');
  assert.ok($$(page.el, '.z-cli code').some((c) => c.textContent === 'zaslon licenses'));
  page.destroy?.();
});

test('settings theme: a preset previews at once, the save bar appears, discard goes back', async () => {
  const ctx = adminContext({ params: { tab: 'theme' } });
  const page = await open(settings, ctx);
  const bar = () => $(page.el, '.z-savebar');
  assert.equal(bar().getAttribute('aria-hidden'), 'true');
  $$(page.el, '.z-presettile').find((t) => t.textContent?.includes('Harbor'))?.click();
  assert.equal(document.documentElement.dataset.theme, 'harbor-light');
  assert.equal(bar().getAttribute('aria-hidden'), 'false');
  assert.match(page.el.textContent ?? '', /Current: Harbor/);
  button(bar(), 'Discard').click();
  assert.equal(document.documentElement.dataset.theme, 'dark');
  assert.equal(bar().getAttribute('aria-hidden'), 'true');
  page.destroy?.();
});

test('settings theme: the mode control, an accent and the app name change the live theme', async () => {
  const ctx = adminContext({ params: { tab: 'theme' } });
  const page = await open(settings, ctx);
  button(page.el, 'Light').click();
  assert.equal(document.documentElement.dataset.theme, 'light');
  $$(page.el, '.z-swatchrow__swatch')[1].click();
  assert.equal(document.documentElement.style.getPropertyValue('--c-accent'), '#7C9CFF');
  const name = /** @type {HTMLInputElement} */ ($$(page.el, 'input').find((i) => i.getAttribute('aria-label') === 'App name'));
  name.value = 'Harbor <Guard>';
  name.dispatchEvent(new window.Event('input', { bubbles: true }));
  assert.equal(ctx.theme.get().appName, 'Harbor Guard');
  page.destroy?.();
});

test('settings theme: save goes through the confirmation and clears the save bar; a refused save keeps it', async () => {
  const ctx = adminContext({ params: { tab: 'theme' } });
  const page = await open(settings, ctx);
  button(page.el, 'Light').click();
  button($(page.el, '.z-savebar'), 'Save').click();
  await settle();
  assert.equal(ctx.confirms.length, 1);
  assert.equal((await ctx.admin.settings()).theme.mode, 'light');
  assert.equal($(page.el, '.z-savebar').getAttribute('aria-hidden'), 'true');
  page.destroy?.();
  const failing = adminContext({ params: { tab: 'theme' }, failSave: true });
  const page2 = await open(settings, failing);
  button(page2.el, 'Dark').click();
  button(page2.el, 'Light').click();
  button($(page2.el, '.z-savebar'), 'Save').click();
  await settle();
  assert.match(failing.toasts.at(-1).message, /Not saved/);
  assert.equal($(page2.el, '.z-savebar').getAttribute('aria-hidden'), 'false');
  page2.destroy?.();
});

test('settings theme: import applies a valid file and names the problem in a bad one; export fills the box', async () => {
  const ctx = adminContext({ params: { tab: 'theme' } });
  const page = await open(settings, ctx);
  button(page.el, 'Export').click();
  const box = /** @type {HTMLTextAreaElement} */ ($$(page.el, 'textarea').find((t) => t.getAttribute('aria-label') === 'theme.yml'));
  assert.match(box.value, /^version: 1\npreset: gate/);
  box.value = box.value.replace('mode: dark', 'mode: light');
  button(page.el, 'Apply import').click();
  assert.equal(ctx.theme.get().mode, 'light');
  box.value = 'version: 2';
  button(page.el, 'Apply import').click();
  assert.match(page.el.textContent ?? '', /Import failed: version must be 1/);
  page.destroy?.();
});

test('settings: a form tab counts changes, saves through the confirmation, and the analyst access is off by default', async () => {
  const ctx = adminContext({ params: { tab: 'security' } });
  const page = await open(settings, ctx);
  const idle = /** @type {HTMLInputElement} */ ($$(page.el, 'input').find((i) => i.getAttribute('aria-label') === 'Idle timeout (minutes)'));
  idle.value = '45';
  idle.dispatchEvent(new window.Event('input', { bubbles: true }));
  assert.equal($(page.el, '.z-savebar').getAttribute('aria-hidden'), 'false');
  button($(page.el, '.z-savebar'), 'Save').click();
  await settle();
  assert.match(ctx.confirms[0].lines[0], /idle: 30 to 45/);
  assert.equal((await ctx.admin.settings()).idle_timeout_minutes, 45);
  page.destroy?.();
  const data = adminContext({ params: { tab: 'data' } });
  const page2 = await open(settings, data);
  const sw = $(page2.el, '.z-switch');
  assert.equal(sw.getAttribute('aria-checked'), 'false');
  assert.match(page2.el.textContent ?? '', /Off by default/);
  sw.click();
  await settle();
  assert.equal(sw.getAttribute('aria-checked'), 'true');
  assert.match(data.confirms[0].loosens, /read the audit history/);
  page2.destroy?.();
});

test('every interactive element and class on every admin page belongs to the catalogue', async () => {
  const INTERACTIVE = 'button, a[href], input, select, textarea, dialog, summary, [role="switch"], [role="tab"]';
  for (const [tab, id] of [['general', 'settings'], ['theme', 'settings'], ['data', 'settings'], ['needs', 'approvals'], ['releases', 'approvals'], ['typed', 'approvals'], ['trusted', 'approvals'], ['history', 'approvals'], ['', 'learn'], ['', 'query'], ['', 'rules'], ['', 'health']]) {
    const mod = await /** @type {any} */ (PAGES.find((p) => p.id === id)).load();
    const mounted = await open(mod.render, adminContext({ params: { tab } }));
    for (const el of [mounted.el, ...mounted.el.querySelectorAll('*')]) {
      for (const cls of el.classList) assert.match(cls, /^z-[a-z0-9]+(__[a-z0-9]+)?$/, `${id}/${tab}: ${cls}`);
      if (el.matches(INTERACTIVE)) assert.ok([...el.classList].some((c) => c.startsWith('z-')) || el.closest('[class*="z-"]'), `${id}/${tab}: ${el.tagName} outside the catalogue`);
      assert.match(el.getAttribute('style') ?? '--_ok:1', /^(?:--_[a-z0-9-]+:[^;]+;?\s*)+$/, `${id}/${tab}: only component-local custom properties in style`);
    }
    mounted.destroy?.();
    mounted.el.remove();
  }
});

test('settings: the language row saves through the confirmation and applies the language at once', async () => {
  const ctx = adminContext({ params: { tab: 'general' } });
  const page = await open(settings, ctx);
  const select = /** @type {HTMLSelectElement} */ ($$(page.el, 'select').find((i) => i.getAttribute('aria-label') === 'Language'));
  assert.deepEqual([...select.options].map((o) => o.textContent), ['System default', 'English', 'Deutsch', 'Русский']);
  assert.equal(select.value, 'system');
  select.value = 'de';
  select.dispatchEvent(new window.Event('change', { bubbles: true }));
  button($(page.el, '.z-savebar'), 'Save').click();
  await settle();
  assert.match(ctx.confirms[0].lines[0], /language: system to de/);
  assert.equal((await ctx.admin.settings()).language, 'de');
  assert.deepEqual(ctx.languages, ['de']);
  page.destroy?.();
});
