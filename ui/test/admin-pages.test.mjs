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
import { AUTOSAVE_MS } from '../lib/autosave.js';

const ADMIN_IDS = Object.freeze(['approvals', 'learn', 'query', 'rules', 'health', 'settings']);

/** @type {ReturnType<typeof installDom>} */
let dom;
/** @type {ReturnType<typeof fakeClock>} */
let clock;
beforeEach(() => { dom = installDom({ motion: 'off' }); clock = fakeClock(); });
afterEach(() => { clock.restore(); dom.restore(); });

const $ = (/** @type {ParentNode} */ root, /** @type {string} */ sel) => /** @type {HTMLElement} */ (root.querySelector(sel));
const $$ = (/** @type {ParentNode} */ root, /** @type {string} */ sel) => [...root.querySelectorAll(sel)].map((e) => /** @type {HTMLElement} */ (e));
/** Lets the pause after the last edit pass, so the page saves, and waits for the save to end. */
const autosave = async () => {
  clock.tick(AUTOSAVE_MS);
  await settle(12);
};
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

/** The header the page set last: its primary action and the quiet ones. */
const headerOf = (/** @type {any} */ ctx) => ctx.headers.at(-1);
const primaries = (/** @type {ParentNode} */ root) => $$(root, '.z-button[data-variant="primary"]');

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
  button(page.el, 'Policy file').click();
  headerOf(ctx).primary.click();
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
  button(page.el, 'Policy file').click();
  headerOf(ctx).primary.click();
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
  button(page.el, 'Try').click();
  headerOf(ctx).primary.click();
  await settle();
  button(page.el, 'Load into editor').click();
  assert.match(/** @type {HTMLTextAreaElement} */ ($(page.el, '.z-editor__text')).value, /user\.ask-kubectl-delete/);
  assert.doesNotMatch((await ctx.admin.policy()).text, /kubectl/);
  page.destroy?.();
});

test('query: the first example runs, Cmd+Enter runs again, errors show, the badge says read-only', async () => {
  const ctx = adminContext();
  const page = await open(query, ctx);
  assert.equal(headerOf(ctx).primary.textContent?.startsWith('Run'), true, 'Run is the primary of the header');
  assert.equal(headerOf(ctx).primary.dataset.variant, 'primary');
  assert.deepEqual(headerOf(ctx).secondary.map((n) => (n.querySelector('button') ?? n).textContent?.replace(/\s+/g, ' ').trim()), ['Examples', 'Save query'], 'Examples and Save query stay quiet');
  assert.equal(primaries(page.el).length, 0, 'the page body has no second primary');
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
  headerOf(ctx).secondary[1].click();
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

test('health: stats, doctor rows with fix commands, the one primary and a filterable log', async () => {
  const ctx = adminContext();
  const page = await open(health, ctx);
  assert.equal($$(page.el, '.z-statrow__stat').length, 4);
  assert.match(page.el.textContent ?? '', /Hook p95/);
  const rows = $$(page.el, '.z-checkrow');
  assert.ok(rows.length >= 5);
  assert.deepEqual(rows.map((r) => r.dataset.status), [...rows.map((r) => r.dataset.status)].sort((a, b) => ['fail', 'warn', 'pass'].indexOf(a) - ['fail', 'warn', 'pass'].indexOf(b)), 'failures first, then warnings, then passes');
  assert.ok($$(page.el, '.z-checkrow .z-cli').length >= 1);
  for (const cli of $$(page.el, '.z-checkrow .z-cli')) assert.match(cli.textContent ?? '', /zaslon [a-z ]+$/, 'the box holds a command');
  for (const cli of $$(page.el, '.z-checkrow .z-cli')) assert.doesNotMatch(cli.textContent ?? '', /`|Run /, 'no sentence in the box');
  assert.ok($$(page.el, '.z-checkrow__detail').some((d) => d.textContent === 'Run zaslon init.'), 'the sentence stands outside the box');
  const header = ctx.headers.at(-1);
  assert.match(header.sub, /need attention/);
  assert.equal(header.primary.textContent, 'Re-run doctor', 'one primary, in the header');
  assert.ok(!header.secondary, 'and nothing else next to it');
  const lines = () => $$(page.el, '.z-logview__line').length;
  const all = lines();
  assert.ok(all > 0);
  button(page.el, 'info').click();
  assert.ok(lines() < all, 'the info level is switched off');
  header.primary.click();
  await settle();
  assert.equal(ctx.toasts.at(-1).message, 'Doctor ran again');
  page.destroy?.();
});

test('every interactive element and class on every admin page belongs to the catalogue', async () => {
  const INTERACTIVE = 'button, a[href], input, select, textarea, dialog, summary, [role="switch"], [role="tab"]';
  for (const [tab, id] of [['appearance', 'settings'], ['notifications', 'settings'], ['security', 'settings'], ['about', 'settings'], ['data', 'settings'], ['needs', 'approvals'], ['releases', 'approvals'], ['typed', 'approvals'], ['trusted', 'approvals'], ['history', 'approvals'], ['', 'learn'], ['', 'query'], ['', 'rules'], ['', 'health']]) {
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

