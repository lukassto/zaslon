import { test, beforeEach, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { adminContext, settle } from './helpers/admin.mjs';
import { fakeClock, installDom } from './helpers/dom.mjs';
import { render as rules } from '../pages/rules.js';

/** @type {ReturnType<typeof installDom>} */
let dom;
/** @type {ReturnType<typeof fakeClock>} */
let clock;
beforeEach(() => { dom = installDom({ motion: 'off' }); clock = fakeClock(); window.location.hash = ''; });
afterEach(() => { clock.restore(); dom.restore(); });

const $ = (/** @type {ParentNode} */ root, /** @type {string} */ sel) => /** @type {HTMLElement} */ (root.querySelector(sel));
const $$ = (/** @type {ParentNode} */ root, /** @type {string} */ sel) => [...root.querySelectorAll(sel)].map((e) => /** @type {HTMLElement} */ (e));
const button = (/** @type {ParentNode} */ root, /** @type {string} */ label) => /** @type {HTMLButtonElement} */ ($$(root, 'button').find((b) => b.textContent?.trim().startsWith(label)));
const headerOf = (/** @type {any} */ ctx) => ctx.headers.at(-1);
const primaries = (/** @type {ParentNode} */ root) => $$(root, '.z-button[data-variant="primary"]');
/** Mounts a page into the document and lets its first loads settle. */
async function open(/** @type {(ctx: any) => { el: HTMLElement, destroy?: () => void }} */ mount, /** @type {any} */ ctx) {
  const page = mount(ctx);
  document.body.appendChild(page.el);
  await settle();
  return page;
}

test('rules: three views share one title and each has one primary action in the header', async () => {
  const ctx = adminContext();
  const page = await open(rules, ctx);
  assert.deepEqual($$(page.el, '.z-tabs__tab').map((b) => b.textContent), ['Rules', 'Try', 'Policy file']);
  const label = () => headerOf(ctx).primary.textContent?.replace(/\s+/g, ' ').trim();
  assert.equal(label(), 'New rule');
  assert.equal(headerOf(ctx).title, 'Rules');
  button(page.el, 'Try').click();
  assert.equal(label(), 'Draft rule');
  assert.equal(headerOf(ctx).title, 'Rules', 'the title does not change with the view');
  button(page.el, 'Policy file').click();
  assert.ok(label()?.startsWith('Save policy'));
  assert.equal(window.location.hash, '#/rules?tab=policy');
  assert.equal(primaries(page.el).length, 0, 'no second primary in the body');
  page.destroy?.();
});

test('rules: the views stay built, so a draft typed in the editor is tried without a reload', async () => {
  const ctx = adminContext();
  const page = await open(rules, ctx);
  button(page.el, 'Policy file').click();
  const area = /** @type {HTMLTextAreaElement} */ ($(page.el, '.z-editor__text'));
  area.value = `${area.value.trimEnd()}\n`;
  area.dispatchEvent(new window.Event('input', { bubbles: true }));
  button(page.el, 'Try').click();
  assert.equal(/** @type {HTMLTextAreaElement} */ ($(page.el, '.z-editor__text')).value, area.value, 'the editor text survived');
  page.destroy?.();
});

test('rules: New rule opens the policy file on a blank rule in the form, and nothing is saved', async () => {
  const ctx = adminContext();
  const page = await open(rules, ctx);
  headerOf(ctx).primary.click();
  await settle();
  assert.ok(headerOf(ctx).primary.textContent?.startsWith('Save policy'));
  assert.match(/** @type {HTMLTextAreaElement} */ ($(page.el, '.z-editor__text')).value, /id: user\.my-rule/);
  const idInput = /** @type {HTMLInputElement} */ ($$(page.el, 'input').find((i) => i.getAttribute('aria-label') === 'Rule id'));
  assert.equal(idInput.value, 'user.my-rule');
  assert.doesNotMatch((await ctx.admin.policy()).text, /my-rule/);
  page.destroy?.();
});

test('rules: the policy file shows what the draft changes as a diff', async () => {
  const ctx = adminContext();
  const page = await open(rules, ctx);
  assert.match(page.el.textContent ?? '', /No changes\. The draft equals the saved file\./);
  const area = /** @type {HTMLTextAreaElement} */ ($(page.el, '.z-editor__text'));
  area.value = area.value.replace('terraform apply changes real infrastructure.', 'terraform apply changes things.');
  area.dispatchEvent(new window.Event('input', { bubbles: true }));
  const diff = $$(page.el, '.z-codeblock__pre[data-variant="diff"]').at(-1);
  assert.ok(diff, 'a diff appears');
  assert.match($$(diff, '.z-codeblock__line[data-state~="del"]')[0].textContent, /^-.*real infrastructure/);
  assert.match($$(diff, '.z-codeblock__line[data-state~="add"]')[0].textContent, /^\+.*changes things/);
  page.destroy?.();
});

test('rules: a rule has its own page with a breadcrumb back, and an unknown id says so', async () => {
  const ctx = adminContext({ params: { open: 'git.push-force' } });
  const page = await open(rules, ctx);
  assert.deepEqual([headerOf(ctx).title, typeof headerOf(ctx).crumb], ['git.push-force', 'object']);
  assert.equal(headerOf(ctx).crumb.textContent, 'Rules');
  assert.equal(headerOf(ctx).primary, undefined, 'no primary on the page of one rule');
  assert.match(page.el.textContent ?? '', /What the rule does/);
  headerOf(ctx).crumb.click();
  assert.equal(headerOf(ctx).primary.textContent?.replace(/\s+/g, ' ').trim(), 'New rule', 'the breadcrumb returns to the browser');
  page.destroy?.();
  const missing = adminContext({ params: { open: 'nope.nope' } });
  const gone = await open(rules, missing);
  assert.equal(headerOf(missing).title, 'Rule not found');
  assert.match(gone.el.textContent ?? '', /may have been renamed or removed/);
  gone.destroy?.();
});

